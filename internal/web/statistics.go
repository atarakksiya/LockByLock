package web

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"lockbylock/internal/game"
)

type statisticsPage struct {
	Started         int
	Completed       int
	Attempts        int
	CompletionRate  string
	AverageDuration string
	Locks           []game.LockStatistics
}

func (c controller) statistics(w http.ResponseWriter, r *http.Request) {
	stats, err := c.game.Statistics(r.Context())
	if err != nil {
		c.internalError(w, err)
		return
	}
	page := statisticsPage{
		Started:         stats.Started,
		Completed:       stats.Completed,
		Attempts:        stats.Attempts,
		CompletionRate:  "—",
		AverageDuration: "Пока нет завершённых прохождений",
		Locks:           stats.Locks,
	}
	if percent, ok := stats.CompletionPercent(); ok {
		value := strconv.FormatFloat(percent, 'f', 1, 64)
		page.CompletionRate = strings.Replace(strings.TrimSuffix(value, ".0"), ".", ",", 1) + "%"
	}
	if stats.AverageSeconds != nil {
		page.AverageDuration = formatAverageDuration(*stats.AverageSeconds)
	}
	c.render(w, "statistics.html", page)
}

func formatAverageDuration(seconds float64) string {
	whole, fraction := math.Modf(math.Round(seconds*10) / 10)
	duration := formatDuration(int64(whole))
	if fraction == 0 {
		return duration
	}
	return fmt.Sprintf("%s,%d с", strings.TrimSuffix(duration, " с"), int(math.Round(fraction*10)))
}
