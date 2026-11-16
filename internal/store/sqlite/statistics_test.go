package sqlite

import (
	"path/filepath"
	"reflect"
	"testing"

	"lockbylock/internal/game"
)

func TestStatisticsCountsSessionsAndAttemptsSeparately(t *testing.T) {
	ctx := t.Context()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "game.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	check := func(want game.Statistics) {
		t.Helper()
		got, err := store.Statistics(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("statistics = %+v, want %+v", got, want)
		}
	}
	check(game.Statistics{
		Locks: []game.LockStatistics{{Position: 1}, {Position: 2}, {Position: 3}},
	})
	if err := store.CreateSession(ctx, "new", "Маша", 300); err != nil {
		t.Fatal(err)
	}
	check(game.Statistics{
		Started: 1,
		Locks:   []game.LockStatistics{{Position: 1, Reached: 1}, {Position: 2}, {Position: 3}},
	})

	_, err = store.db.ExecContext(ctx, `
		INSERT INTO sessions (id, nickname, started_at, current_lock_id, finished_at) VALUES
		    ('masha', 'Маша', 100, 3, 110),
		    ('ilya', 'Илья', 200, 2, NULL),
		    ('sasha', 'Саша', 400, 3, 411);
		INSERT INTO attempts (session_id, lock_id, submission_id, answer, is_correct, submitted_at) VALUES
		    ('masha', 1, 'm1', '12', 0, 100),
		    ('masha', 1, 'm2', '12', 0, 101),
		    ('masha', 1, 'm3', '16', 1, 102),
		    ('masha', 2, 'm4', 'ключ', 1, 106),
		    ('masha', 3, 'm5', '79', 1, 110),
		    ('ilya', 1, 'i1', '16', 1, 201),
		    ('ilya', 1, 'i2', '16', 1, 202),
		    ('sasha', 1, 's1', '16', 1, 402),
		    ('sasha', 2, 's2', 'замок', 0, 403),
		    ('sasha', 2, 's3', 'замок', 0, 404),
		    ('sasha', 2, 's4', 'ключ', 1, 407),
		    ('sasha', 3, 's5', '79', 1, 411);`)
	if err != nil {
		t.Fatal(err)
	}
	average := 10.5
	check(game.Statistics{
		Started:        4,
		Completed:      2,
		Attempts:       12,
		AverageSeconds: &average,
		Locks: []game.LockStatistics{
			{Position: 1, Reached: 4, Opened: 3, Errors: 2},
			{Position: 2, Reached: 3, Opened: 2, Errors: 2},
			{Position: 3, Reached: 2, Opened: 2},
		},
	})
}
