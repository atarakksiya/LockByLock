package sqlite

import (
	"path/filepath"
	"reflect"
	"testing"

	"lockbylock/internal/game"
)

func TestHistoryCountsAttemptsAndKeepsEmptySessions(t *testing.T) {
	ctx := t.Context()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "game.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	_, err = store.db.ExecContext(ctx, `
		INSERT INTO sessions (id, nickname, started_at, current_lock_id, finished_at) VALUES
		    ('incomplete', 'Илья', 110, 2, NULL),
		    ('empty', 'Маша', 110, 1, NULL),
		    ('completed', 'Маша', 100, 3, 100);
		INSERT INTO attempts (session_id, lock_id, submission_id, answer, is_correct, submitted_at) VALUES
		    ('completed', 1, 'form-a', '12', 0, 100),
		    ('completed', 1, 'form-b', '16', 1, 100),
		    ('completed', 2, 'form-c', 'ключ', 1, 100),
		    ('completed', 3, 'form-d', '79', 1, 100),
		    ('incomplete', 1, 'form-e', '16', 1, 110);`)
	if err != nil {
		t.Fatal(err)
	}

	entries, err := store.History(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var zeroSeconds int64
	want := []game.HistoryEntry{
		{Nickname: "Маша", StartedAt: 110, LockPosition: 1, Attempts: 0},
		{Nickname: "Илья", StartedAt: 110, LockPosition: 2, Attempts: 1},
		{Nickname: "Маша", StartedAt: 100, LockPosition: 3, Attempts: 4, DurationSeconds: &zeroSeconds},
	}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("history = %+v, want %+v", entries, want)
	}
}
