package game

import "context"

type Statistics struct {
	Started        int
	Completed      int
	Attempts       int
	AverageSeconds *float64
	Locks          []LockStatistics
}

type LockStatistics struct {
	Position int
	Reached  int
	Opened   int
	Errors   int
}

func (s Statistics) CompletionPercent() (float64, bool) {
	if s.Started == 0 {
		return 0, false
	}
	return 100 * float64(s.Completed) / float64(s.Started), true
}

func (g *Game) Statistics(ctx context.Context) (Statistics, error) {
	return g.repo.Statistics(ctx)
}
