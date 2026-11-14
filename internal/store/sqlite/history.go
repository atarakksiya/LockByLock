package sqlite

import (
	"context"

	"lockbylock/internal/game"
)

func (s *Store) History(ctx context.Context) ([]game.HistoryEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.nickname, s.started_at, l.position, COUNT(a.id), s.finished_at - s.started_at
		FROM sessions s
		JOIN locks l ON l.id = s.current_lock_id
		LEFT JOIN attempts a ON a.session_id = s.id
		GROUP BY s.id
		ORDER BY s.started_at DESC, s.rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []game.HistoryEntry
	for rows.Next() {
		var entry game.HistoryEntry
		if err := rows.Scan(&entry.Nickname, &entry.StartedAt, &entry.LockPosition, &entry.Attempts, &entry.DurationSeconds); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}
