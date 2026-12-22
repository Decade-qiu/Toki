package analytics

import (
	"testing"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

func TestReportBoundaries(t *testing.T) {
	loc, _ := time.LoadLocation("America/Los_Angeles")
	for _, test := range []struct {
		month      time.Month
		day, count int
	}{{3, 8, 23}, {11, 1, 25}} {
		start := time.Date(2026, test.month, test.day, 0, 0, 0, 0, loc)
		end := start.AddDate(0, 0, 1)
		q := RangeQuery{Start: start, End: end, PreviousStart: start.AddDate(0, 0, -1), PreviousEnd: start, Zone: loc.String(), Minutes: 60}
		events := []domain.UsageEvent{
			bucket("a", "codex", "gpt", start.Add(-time.Minute), 10),
			bucket("b", "codex", "gpt", start, 20),
			bucket("c", "codex", "gpt", end.Add(-time.Minute), 40),
			bucket("d", "codex", "gpt", end, 80),
			session("session", "codex", start, 5),
		}
		r, err := Report(events, q)
		if err != nil || len(r.Daily) != test.count || r.Daily[0].Tokens != 20 || r.Daily[test.count-1].Tokens != 40 ||
			r.Totals.Total != 60 || r.PreviousTotals.Total != 10 || r.Messages != 5 {
			t.Fatalf("range: %+v %v", r, err)
		}
		q.End = start
		if _, err := Report(events, q); err == nil {
			t.Fatal("accepted empty range")
		}
	}
}
