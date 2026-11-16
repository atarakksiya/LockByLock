package game

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalidNickname = errors.New("invalid nickname")
	ErrSessionNotFound = errors.New("session not found")
	ErrGameInProgress  = errors.New("game in progress")
	ErrStaleForm       = errors.New("stale attempt form")
)

const lastLockPosition = 3

type Session struct {
	ID       string
	Nickname string
	Lock     Lock
	Finished bool
}

type Submission struct {
	ID           string
	SessionKey   string
	LockPosition int
}

type Attempt struct {
	SessionID    string
	LockID       int
	SubmissionID string
	Answer       string
	IsCorrect    bool
	SubmittedAt  int64
	// Zero on a correct attempt means the session is complete.
	NextLockPosition int
}

type Result struct {
	Nickname   string
	StartedAt  int64
	FinishedAt int64
	Attempts   int
	Errors     int
}

func (r Result) DurationSeconds() int64 {
	return r.FinishedAt - r.StartedAt
}

type HistoryEntry struct {
	Nickname        string
	StartedAt       int64
	LockPosition    int
	Attempts        int
	DurationSeconds *int64
}

type Repository interface {
	CreateSession(ctx context.Context, id, nickname string, startedAt int64) error
	Session(ctx context.Context, id string) (Session, error)
	RecordAttempt(ctx context.Context, attempt Attempt) error
	Result(ctx context.Context, id string) (Result, error)
	History(ctx context.Context) ([]HistoryEntry, error)
	Statistics(ctx context.Context) (Statistics, error)
}

type Game struct {
	repo Repository
}

func New(repo Repository) *Game {
	return &Game{repo: repo}
}

func (g *Game) Start(ctx context.Context, nickname string) (string, error) {
	nickname = strings.TrimSpace(nickname)
	if nickname == "" || !utf8.ValidString(nickname) || utf8.RuneCountInString(nickname) > 40 {
		return "", ErrInvalidNickname
	}
	id := rand.Text()
	if err := g.repo.CreateSession(ctx, id, nickname, time.Now().Unix()); err != nil {
		return "", err
	}
	return id, nil
}

func (g *Game) Session(ctx context.Context, id string) (Session, error) {
	if id == "" {
		return Session{}, ErrSessionNotFound
	}
	return g.repo.Session(ctx, id)
}

func (g *Game) Result(ctx context.Context, id string) (Result, error) {
	if id == "" {
		return Result{}, ErrSessionNotFound
	}
	return g.repo.Result(ctx, id)
}

func (g *Game) History(ctx context.Context) ([]HistoryEntry, error) {
	return g.repo.History(ctx)
}

func (s Session) NewSubmission() Submission {
	return Submission{
		ID:           rand.Text(),
		SessionKey:   s.formKey(),
		LockPosition: s.Lock.Position,
	}
}

func (s Session) formKey() string {
	sum := sha256.Sum256([]byte(s.ID))
	return hex.EncodeToString(sum[:])
}

func (g *Game) Submit(ctx context.Context, sessionID string, form Submission, answer string) (AnswerResult, error) {
	session, err := g.Session(ctx, sessionID)
	if err != nil {
		return "", err
	}
	if session.Finished || form.ID == "" || form.LockPosition != session.Lock.Position ||
		subtle.ConstantTimeCompare([]byte(form.SessionKey), []byte(session.formKey())) != 1 {
		return "", ErrStaleForm
	}

	answer = strings.TrimSpace(answer)
	result := session.Lock.checkAnswer(answer)
	if result == AnswerEmpty {
		return result, nil
	}
	attempt := Attempt{
		SessionID:    session.ID,
		LockID:       session.Lock.ID,
		SubmissionID: form.ID,
		Answer:       answer,
		IsCorrect:    result == AnswerCorrect,
		SubmittedAt:  time.Now().Unix(),
	}
	if attempt.IsCorrect {
		if session.Lock.Position == lastLockPosition {
			result = AnswerFinished
		} else {
			attempt.NextLockPosition = session.Lock.Position + 1
		}
	}
	if err := g.repo.RecordAttempt(ctx, attempt); err != nil {
		return "", err
	}
	return result, nil
}
