package sqlite

import (
	"context"
	"database/sql"

	"lockbylock/internal/game"
)

func (s *Store) Statistics(ctx context.Context) (game.Statistics, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return game.Statistics{}, err
	}
	defer tx.Rollback()

	var stats game.Statistics
	err = tx.QueryRowContext(ctx, `
		SELECT COUNT(*), COUNT(finished_at), (SELECT COUNT(*) FROM attempts),
		       AVG(finished_at - started_at)
		FROM sessions`).Scan(&stats.Started, &stats.Completed, &stats.Attempts, &stats.AverageSeconds)
	if err != nil {
		return game.Statistics{}, err
	}

	rows, err := tx.QueryContext(ctx, `
		WITH lock_attempts AS (
		    SELECT lock_id,
		           COUNT(DISTINCT CASE WHEN is_correct = 1 THEN session_id END) AS opened,
		           COUNT(CASE WHEN is_correct = 0 THEN 1 END) AS errors
		    FROM attempts
		    GROUP BY lock_id
		)
		SELECT l.position,
		       CASE WHEN l.position = 1 THEN ? ELSE COALESCE(previous.opened, 0) END,
		       COALESCE(current.opened, 0), COALESCE(current.errors, 0)
		FROM locks l
		LEFT JOIN lock_attempts current ON current.lock_id = l.id
		LEFT JOIN locks previous_lock ON previous_lock.position = l.position - 1
		LEFT JOIN lock_attempts previous ON previous.lock_id = previous_lock.id
		ORDER BY l.position`, stats.Started)
	if err != nil {
		return game.Statistics{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var lock game.LockStatistics
		if err := rows.Scan(&lock.Position, &lock.Reached, &lock.Opened, &lock.Errors); err != nil {
			return game.Statistics{}, err
		}
		stats.Locks = append(stats.Locks, lock)
	}
	if err := rows.Err(); err != nil {
		return game.Statistics{}, err
	}
	if err := tx.Commit(); err != nil {
		return game.Statistics{}, err
	}
	return stats, nil
}
