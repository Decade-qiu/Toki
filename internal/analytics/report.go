package analytics

import (
	"errors"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

// RangeQuery carries resolved instants. Calendar and comparison policy live in
// TokiCore. A report never reinterprets the bounds as server-local midnights.
type RangeQuery struct {
	Start         time.Time
	End           time.Time
	PreviousStart time.Time
	PreviousEnd   time.Time
	Zone          string
	Minutes       int
	Rhythm        *RhythmFilter
}

func Report(events []domain.UsageEvent, query RangeQuery) (PeriodStats, error) {
	loc, err := time.LoadLocation(query.Zone)
	if err != nil || query.Zone == "" || query.Start.IsZero() || !query.Start.Before(query.End) ||
		query.PreviousStart.IsZero() != query.PreviousEnd.IsZero() ||
		(!query.PreviousStart.IsZero() && (!query.PreviousStart.Before(query.PreviousEnd) || query.PreviousEnd.After(query.Start))) ||
		(query.Minutes != 0 && query.Minutes != 60) ||
		(query.Minutes != 0 && query.End.Sub(query.Start) > 32*24*time.Hour) {
		return PeriodStats{}, errors.New("invalid report range")
	}
	current := window{query.Start, query.End, true, true}
	previous := window{query.PreviousStart, query.PreviousEnd, true, true}
	definition := periodDefinition{key: "report", step: time.Duration(query.Minutes) * time.Minute, axisEnd: query.End}
	return aggregate(events, definition, current, previous, !query.PreviousStart.IsZero(), loc), nil
}
