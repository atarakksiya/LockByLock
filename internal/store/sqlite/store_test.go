package sqlite

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"lockbylock/internal/game"
)

func TestForeignKeysOnPooledConnections(t *testing.T) {
	store, err := Open(t.Context(), filepath.Join(t.TempDir(), "game.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for range 2 {
		conn, err := store.db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close() // Hold the connection so the next call opens another one.
		var foreignKeys int
		if err := conn.QueryRowContext(t.Context(), "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
			t.Fatal(err)
		}
		if foreignKeys != 1 {
			t.Fatal("SQLite connection does not enforce foreign keys")
		}
	}
}

func TestOnlyOneConcurrentCorrectAttemptIsRecorded(t *testing.T) {
	ctx := t.Context()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "game.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.CreateSession(ctx, "session", "Маша", 1); err != nil {
		t.Fatal(err)
	}
	session, err := store.Session(ctx, "session")
	if err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	for _, id := range []string{"first", "second"} {
		go func() {
			<-start
			results <- store.RecordAttempt(ctx, game.Attempt{
				SessionID: "session", LockID: session.Lock.ID, SubmissionID: id,
				Answer: "16", IsCorrect: true, SubmittedAt: 2, NextLockPosition: 2,
			})
		}()
	}
	close(start)
	accepted := 0
	for range 2 {
		err := <-results
		switch {
		case err == nil:
			accepted++
		case !errors.Is(err, game.ErrStaleForm):
			t.Error(err)
		}
	}
	if accepted != 1 {
		t.Errorf("accepted %d correct attempts, want 1", accepted)
	}
	session, err = store.Session(ctx, "session")
	if err != nil {
		t.Fatal(err)
	}
	if session.Finished || session.Lock.Position != 2 {
		t.Errorf("session finished = %t, lock = %d, want an unfinished session at lock 2", session.Finished, session.Lock.Position)
	}
}

func TestAttemptRollsBackWhenProgressCannotBeSaved(t *testing.T) {
	ctx := t.Context()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "game.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.CreateSession(ctx, "session", "Маша", 1); err != nil {
		t.Fatal(err)
	}
	session, err := store.Session(ctx, "session")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordAttempt(ctx, game.Attempt{
		SessionID: "session", LockID: session.Lock.ID, SubmissionID: "first",
		Answer: "16", IsCorrect: true, SubmittedAt: 2, NextLockPosition: 4,
	}); err == nil {
		t.Fatal("expected an error when advancing to a missing lock")
	}
	var attempts int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM attempts`).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if attempts != 0 {
		t.Errorf("stored %d attempts despite rollback, want 0", attempts)
	}
}

func TestMigrateUnfinishedSessionsFromVersionOne(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "previous.sqlite")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	if _, err := legacy.ExecContext(ctx, initialSchema); err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.ExecContext(ctx, `
		INSERT INTO sessions (id, nickname, started_at, current_lock_id)
		VALUES ('opened', 'Маша', 1, 1), ('retry', 'Илья', 1, 1), ('new', 'Саша', 1, 1);
		INSERT INTO attempts (session_id, lock_id, submission_id, answer, is_correct, submitted_at)
		VALUES ('opened', 1, 'form-a', '16', 1, 2), ('retry', 1, 'form-b', '12', 0, 2);`); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	store, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for id, position := range map[string]int{"opened": 2, "retry": 1, "new": 1} {
		session, err := store.Session(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if session.Lock.Position != position || session.Finished {
			t.Errorf("session %s finished = %t, lock = %d, want an unfinished session at lock %d", id, session.Finished, session.Lock.Position, position)
		}
	}
	var attempts, version int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM attempts`).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 || version != 2 {
		t.Errorf("got %d attempts and schema version %d, want 2 attempts and version 2", attempts, version)
	}
}
