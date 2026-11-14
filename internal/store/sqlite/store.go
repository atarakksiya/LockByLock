package sqlite

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"

	_ "modernc.org/sqlite"

	"lockbylock/internal/game"
)

//go:embed 001_initial.sql
var initialSchema string

//go:embed 002_advance_opened_locks.sql
var advanceOpenedLocks string

type Store struct {
	db *sql.DB
}

func Open(ctx context.Context, path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dsn := url.URL{
		Scheme: "file",
		Path:   filepath.ToSlash(abs),
		RawQuery: url.Values{
			"_pragma": {"foreign_keys(1)", "busy_timeout(5000)"},
			"_txlock": {"immediate"},
		}.Encode(),
	}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("apply SQLite migrations: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		if _, err := tx.ExecContext(ctx, initialSchema); err != nil {
			return err
		}
		fallthrough
	case 1:
		if _, err := tx.ExecContext(ctx, advanceOpenedLocks); err != nil {
			return err
		}
	case 2:
	default:
		return fmt.Errorf("unsupported database schema version %d", version)
	}
	return tx.Commit()
}

func (s *Store) CreateSession(ctx context.Context, id, nickname string, startedAt int64) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (id, nickname, started_at, current_lock_id)
		VALUES (?, ?, ?, (SELECT id FROM locks WHERE position = 1))`, id, nickname, startedAt)
	return err
}

func (s *Store) Session(ctx context.Context, id string) (game.Session, error) {
	session := game.Session{ID: id}
	var lockID, position int
	var prompt, answer string
	err := s.db.QueryRowContext(ctx, `
		SELECT s.nickname, l.id, l.position, l.prompt, l.correct_answer, s.finished_at IS NOT NULL
		FROM sessions s JOIN locks l ON l.id = s.current_lock_id
		WHERE s.id = ?`, id).Scan(&session.Nickname, &lockID, &position, &prompt, &answer, &session.Finished)
	if errors.Is(err, sql.ErrNoRows) {
		return game.Session{}, game.ErrSessionNotFound
	}
	if err != nil {
		return game.Session{}, err
	}
	session.Lock = game.NewLock(lockID, position, prompt, answer)
	return session, nil
}

func (s *Store) RecordAttempt(ctx context.Context, attempt game.Attempt) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO attempts (session_id, lock_id, submission_id, answer, is_correct, submitted_at)
		SELECT s.id, s.current_lock_id, ?, ?, ?, ?
		FROM sessions s
		WHERE s.id = ? AND s.current_lock_id = ? AND s.finished_at IS NULL
		ON CONFLICT (session_id, submission_id) DO NOTHING`,
		attempt.SubmissionID, attempt.Answer, attempt.IsCorrect, attempt.SubmittedAt,
		attempt.SessionID, attempt.LockID)
	if err := requireSingleChange(result, err); err != nil {
		return err
	}
	if attempt.IsCorrect {
		if attempt.NextLockPosition != 0 {
			result, err = tx.ExecContext(ctx, `
				UPDATE sessions SET current_lock_id = (SELECT id FROM locks WHERE position = ?)
				WHERE id = ? AND current_lock_id = ? AND finished_at IS NULL`,
				attempt.NextLockPosition, attempt.SessionID, attempt.LockID)
		} else {
			result, err = tx.ExecContext(ctx, `
				UPDATE sessions SET finished_at = ?
				WHERE id = ? AND current_lock_id = ? AND finished_at IS NULL`,
				attempt.SubmittedAt, attempt.SessionID, attempt.LockID)
		}
		if err := requireSingleChange(result, err); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func requireSingleChange(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return game.ErrStaleForm
	}
	return nil
}

func (s *Store) Result(ctx context.Context, id string) (game.Result, error) {
	var result game.Result
	var finishedAt sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT s.nickname, s.started_at, s.finished_at, COUNT(a.id),
		       COUNT(CASE WHEN a.is_correct = 0 THEN 1 END)
		FROM sessions s LEFT JOIN attempts a ON a.session_id = s.id
		WHERE s.id = ?
		GROUP BY s.id`, id).Scan(&result.Nickname, &result.StartedAt, &finishedAt, &result.Attempts, &result.Errors)
	if errors.Is(err, sql.ErrNoRows) {
		return game.Result{}, game.ErrSessionNotFound
	}
	if err != nil {
		return game.Result{}, err
	}
	if !finishedAt.Valid {
		return game.Result{}, game.ErrGameInProgress
	}
	result.FinishedAt = finishedAt.Int64
	return result, nil
}
