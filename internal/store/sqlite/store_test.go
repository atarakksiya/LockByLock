package sqlite

import (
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
				Answer: "16", IsCorrect: true, SubmittedAt: 2,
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
}
