package analytics

import (
	"testing"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

func TestRhythmPartialWeeks(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	start := time.Date(2026, 12, 7, 0, 0, 0, 0, loc)
	end := start.AddDate(0, 0, 14).Add(65 * time.Minute)
	events := []domain.UsageEvent{
		bucket("a", "codex", "gpt", start.UTC(), 10),
		bucket("b", "codex", "gpt", start.Add(30*time.Minute), 5),
		session("s", "codex", start.AddDate(0, 0, 1), 10),
		bucket("c", "codex", "gpt", start.AddDate(0, 0, 14), 7),
		bucket("end", "codex", "gpt", end, 100),
	}
	events[0].EstimatedCostCents = 13
	events[2].InputTokens = 50
	r, err := Report(events, RangeQuery{Start: start, End: end, Zone: loc.String()})
	if err != nil || len(r.ActivityHours) != 168 {
		t.Fatalf("hours=%d err=%v", len(r.ActivityHours), err)
	}
	h := r.ActivityHours
	if h[24] != (ActivityHour{Tokens: 22, CostCents: 13, Days: 3, CoveredDays: 2, ActiveDays: 2}) ||
		h[25] != (ActivityHour{Days: 3, CoveredDays: 2}) || h[26].Days != 2 || h[48] != (ActivityHour{Days: 2}) {
		t.Fatalf("unexpected Monday/Tuesday: %+v %+v %+v %+v", h[24], h[25], h[26], h[48])
	}
}

func TestRhythmDST(t *testing.T) {
	loc, _ := time.LoadLocation("America/Los_Angeles")
	for _, tc := range []struct {
		month      time.Month
		day, hours int
	}{{3, 8, 23}, {11, 1, 25}} {
		start := time.Date(2026, tc.month, tc.day, 0, 0, 0, 0, loc)
		end := start.AddDate(0, 0, 1)
		var events []domain.UsageEvent
		for at := start; at.Before(end); at = at.Add(time.Hour) {
			events = append(events, bucket(at.String(), "codex", "gpt", at.UTC(), 1))
		}
		r, err := Report(events, RangeQuery{Start: start, End: end, Zone: loc.String()})
		if err != nil {
			t.Fatal(err)
		}
		h := r.ActivityHours
		if tc.hours == 23 && h[2].Days != 0 || tc.hours == 25 && (h[1].Tokens != 2 || h[1].ActiveDays != 1 || h[1].Days != 1) {
			t.Fatalf("DST: %+v", h[:4])
		}
		if h[24].Days != 0 || h[23].Tokens != 1 {
			t.Fatal("wrong local day boundary")
		}
	}
}

func TestRhythmPresetsAndEmptyHistory(t *testing.T) {
	now := time.Date(2026, 12, 23, 9, 15, 0, 0, time.Local)
	events := []domain.UsageEvent{
		bucket("a", "codex", "gpt", now.AddDate(-1, 0, 0), 12),
		bucket("b", "codex", "gpt", now.Add(-time.Hour), 4),
	}
	events[1].EstimatedCostCents = 9
	s := Build(events, nil, now, nil)
	for k, p := range s.Periods {
		var tokens, cents int64
		for _, h := range p.ActivityHours {
			tokens += h.Tokens
			cents += h.CostCents
		}
		if len(p.ActivityHours) != 168 || tokens != p.Totals.Total || cents != p.Totals.CostCents {
			t.Fatalf("bad totals for %s", k)
		}
	}
	empty := Build(nil, nil, now, nil)
	h := empty.Periods["day"].ActivityHours[3*24:]
	if h[9].Days != 1 || h[9].CoveredDays != 0 || h[10].Days != 0 || empty.Periods["all"].ActivityHours[0].Days != 0 {
		t.Fatal("empty vs future")
	}
}

func TestFilteredRhythm(t *testing.T) {
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	events := []domain.UsageEvent{
		bucket("a", "codex@desktop", "gpt-5-2026-10-02", at, 12),
		bucket("b", "codex", "other", at, 8),
		bucket("c", "codex", "gpt-5", at, 7),
		bucket("d", "other", "gpt-5", at.AddDate(0, 0, 7), 5),
		session("e", "codex@desktop", at, 5),
		session("f", "codex", at.Add(time.Minute), 3),
		session("g", "other", at.AddDate(0, 0, 7), 2),
		session("h", "antigravity", at.AddDate(0, 0, -4), 2),
	}
	events[0].EstimatedCostCents = 4
	events[2].Project = "another"
	events[7].LastMessageAt = &at
	filter := RhythmFilter{Source: "codex", Model: "gpt-5"}
	q := RangeQuery{Start: at, End: at.AddDate(0, 0, 8), Zone: "UTC", Rhythm: &filter}
	cell := func() ActivityHour {
		h, err := FilteredRhythm(events, q)
		if err != nil || len(h) != 168 {
			t.Fatalf("bad result: %v", err)
		}
		return h[34]
	}
	if got := cell(); got.Tokens != 19 || got.CostCents != 4 || got.CoveredDays != 2 || got.ActiveDays != 1 {
		t.Fatal(got)
	}
	filter.Model = ""
	if got := cell(); got.Tokens != 27 || got.ActiveDays != 1 || got.CoveredDays != 2 {
		t.Fatal(got)
	}
	filter = RhythmFilter{}
	q.Rhythm = nil
	r, err := Report(events, q)
	if err != nil || r.Sessions != 4 || r.ActivityHours[34].Tokens != 32 {
		t.Fatal("session totals must remain independent of the grid")
	}
	q.Rhythm = &filter
	if got := cell(); got != r.ActivityHours[34] {
		t.Fatal(got)
	}
	q.Start = time.Time{}
	filter.Source = "other"
	if got := cell(); got.Tokens != 5 || got.ActiveDays != 1 {
		t.Fatal(got)
	}
}

func TestRhythmIgnoresSessionOnlyDays(t *testing.T) {
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	e := session("session", "codex", at, 50)
	e.InputTokens = 100
	e.EstimatedCostCents = 20
	q := RangeQuery{Start: at, End: at.Add(time.Hour), Zone: "UTC"}
	report, err := Report([]domain.UsageEvent{e}, q)
	if err != nil || report.ActivityHours[34] != (ActivityHour{Days: 1}) {
		t.Fatalf("session leaked into grid: %v", err)
	}
	q.Rhythm = &RhythmFilter{Source: "codex"}
	hours, err := FilteredRhythm([]domain.UsageEvent{e}, q)
	if err != nil || hours[34] != report.ActivityHours[34] {
		t.Fatalf("session leaked into filter: %v", err)
	}
}
