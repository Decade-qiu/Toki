package analytics

import (
	"errors"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

// ActivityHours is indexed by Go weekday (Sunday = 0), then local hour.
// Days counts dates in the window, not elapsed hours: a repeated hour on
// fall-back Sunday contributes both buckets but only one date.
type ActivityHour struct {
	Tokens      int64 `json:"tokens"`
	CostCents   int64 `json:"cost_cents"`
	Days        int   `json:"days"`
	CoveredDays int   `json:"covered_days"`
	ActiveDays  int   `json:"active_days"`
}

// RhythmFilter applies only to the Insights grid. The report's other
// breakdowns and date coverage remain independent of the selection.
type RhythmFilter struct {
	Source, Model string
}

type rhythm struct {
	hours  [7 * 24]ActivityHour
	dates  map[int]uint32
	first  time.Time
	filter RhythmFilter
}

func newRhythm(filter RhythmFilter) *rhythm {
	return &rhythm{dates: make(map[int]uint32), filter: filter}
}

func civilDay(t time.Time) int { return t.Year()*1000 + t.YearDay() }

// Only usage buckets enter the grid. Track hours in a per-date bit mask
// so multiple buckets in the same local hour count as one active date.
func (r *rhythm) record(event *domain.UsageEvent, loc *time.Location, tokens int64) {
	at := event.Timestamp.In(loc)
	if r.first.IsZero() || at.Before(r.first) {
		r.first = at
	}
	date := civilDay(at)
	active, recorded := r.dates[date]
	// Keep dates with other agents or models in the average denominator.
	if !recorded {
		r.dates[date] = 0
	}
	if r.filter.Source != "" {
		if source, _ := splitSourceVia(event.Source); source != r.filter.Source {
			return
		}
	}
	if r.filter.Model != "" && CanonicalModel(event.Model) != r.filter.Model {
		return
	}
	cell := &r.hours[int(at.Weekday())*24+at.Hour()]
	cell.Tokens += tokens
	cell.CostCents += event.EstimatedCostCents
	bit := uint32(1) << at.Hour()
	if tokens > 0 && active&bit == 0 {
		cell.ActiveDays++
		r.dates[date] = active | bit
	}
}

// FilteredRhythm reads historical events on demand. Avoid materializing
// every combination of agent and model in each snapshot.
func FilteredRhythm(events []domain.UsageEvent, q RangeQuery) ([]ActivityHour, error) {
	loc, err := time.LoadLocation(q.Zone)
	if err != nil || q.Zone == "" || q.Rhythm == nil || q.End.IsZero() || !q.Start.Before(q.End) {
		return nil, errors.New("invalid rhythm range")
	}
	w := window{q.Start, q.End, !q.Start.IsZero(), true}
	pattern := newRhythm(*q.Rhythm)
	for i := range events {
		event := &events[i]
		if event.RecordType != domain.UsageRecordSession && w.contains(event.Timestamp) {
			pattern.record(event, loc, event.TotalTokens())
		}
	}
	return pattern.finish(w, loc), nil
}

func (r *rhythm) finish(w window, loc *time.Location) []ActivityHour {
	start := w.since.In(loc)
	if !w.hasSince {
		if r.first.IsZero() {
			return r.hours[:]
		}
		start = r.first
	}
	// Visit wall-hour boundaries and zone transitions, including fractional
	// shifts. Do not invent a zero for a skipped hour or a date without any
	// usage history. Within recorded dates zero means no recorded tokens.
	var seen uint32
	var lastDate int
	for at := start; at.Before(w.until); {
		date := civilDay(at)
		if date != lastDate {
			lastDate, seen = date, 0
		}
		bit := uint32(1) << at.Hour()
		if seen&bit == 0 {
			cell := &r.hours[int(at.Weekday())*24+at.Hour()]
			cell.Days++
			if _, recorded := r.dates[date]; recorded {
				cell.CoveredDays++
			}
			seen |= bit
		}
		next := at.Add(time.Hour - time.Duration(at.Minute())*time.Minute -
			time.Duration(at.Second())*time.Second - time.Duration(at.Nanosecond()))
		if _, end := at.ZoneBounds(); end.After(at) && end.Before(next) {
			next = end
		}
		at = next
	}
	return r.hours[:]
}
