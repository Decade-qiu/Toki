// Package analytics performs local usage aggregation entirely on this machine
// without any account, upload, or network call:
//
//   - windows are resolved to client-local midnight boundaries and capped at the snapshot time;
//   - bucket rows are deduplicated per conflict key with a per-column maximum
//     before being summed (each collector report carries a running total, not a
//     delta), which domain.DeduplicateEvents already did for us;
//   - sessions and messages come only from session records, never from token
//     buckets;
//   - cost is rounded to whole cents once per bucket and only then summed.
package analytics

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

const SnapshotSchemaVersion = 2

// HeatmapCellCount is the fixed width of the yearly activity grid.
const HeatmapCellCount = 365

type Snapshot struct {
	SchemaVersion   int                    `json:"schema_version"`
	GeneratedAt     time.Time              `json:"generated_at"`
	Periods         map[string]PeriodStats `json:"periods"`
	Heatmap         []DailyPoint           `json:"heatmap"`
	HistoryFrom     string                 `json:"history_from,omitempty"`
	HeatmapTopModel string                 `json:"heatmap_top_model,omitempty"`
	Sources         []SourceSummary        `json:"sources"`
	Quotas          []domain.QuotaCard     `json:"quotas"`
	LastRefresh     *RefreshSummary        `json:"last_refresh,omitempty"`
}

type RefreshSummary struct {
	StartedAt  time.Time                `json:"started_at"`
	FinishedAt time.Time                `json:"finished_at"`
	Sources    []RefreshSourceSummary   `json:"sources"`
	Providers  []RefreshProviderSummary `json:"providers"`
}

type RefreshSourceSummary struct {
	Source     string `json:"source"`
	EventCount int    `json:"event_count"`
	DurationMS int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
}

type RefreshProviderSummary struct {
	Provider string `json:"provider"`
	Status   string `json:"status"`
	Stale    bool   `json:"stale,omitempty"`
}

type SourceSummary struct {
	Source     string    `json:"source"`
	EventCount int       `json:"event_count"`
	LastEvent  time.Time `json:"last_event"`
}

type PeriodStats struct {
	Key                string         `json:"key"`
	Range              string         `json:"range"`
	Label              string         `json:"label"`
	StartsAt           *time.Time     `json:"starts_at,omitempty"`
	Totals             TokenTotals    `json:"totals"`
	HasPrevious        bool           `json:"has_previous,omitempty"`
	PreviousTotals     TokenTotals    `json:"previous_totals,omitempty"`
	DeltaTokensPercent float64        `json:"delta_tokens_percent,omitempty"`
	DeltaCostPercent   float64        `json:"delta_cost_percent,omitempty"`
	EventCount         int            `json:"event_count"`
	Sessions           int            `json:"sessions"`
	Messages           int            `json:"messages"`
	UserMessages       int            `json:"user_messages"`
	DurationSeconds    int            `json:"duration_seconds,omitempty"`
	ActiveSeconds      int            `json:"active_seconds,omitempty"`
	ActivityHours      []ActivityHour `json:"activity_hours,omitempty"`
	Daily              []DailyPoint   `json:"daily"`
	BySource           []Breakdown    `json:"by_source"`
	ByModel            []Breakdown    `json:"by_model"`
	ByProject          []Breakdown    `json:"by_project"`
	Skills             []SkillItem    `json:"skills"`
	MCPTools           []CountItem    `json:"mcp_tools"`
}

type TokenTotals struct {
	Input         int64 `json:"input"`
	Output        int64 `json:"output"`
	Cached        int64 `json:"cached"`
	CacheCreation int64 `json:"cache_creation"`
	Reasoning     int64 `json:"reasoning"`
	Total         int64 `json:"total"`
	CostCents     int64 `json:"cost_cents"`
}

type DailyPoint struct {
	Date          string `json:"date"`
	Tokens        int64  `json:"tokens"`
	Input         int64  `json:"input"`
	Output        int64  `json:"output"`
	Cached        int64  `json:"cached"`
	CacheCreation int64  `json:"cache_creation"`
	Reasoning     int64  `json:"reasoning"`
	CostCents     int64  `json:"cost_cents"`
	Sessions      int    `json:"sessions"`
	Messages      int    `json:"messages"`
	UserMessages  int    `json:"user_messages"`
	TopModel      string `json:"top_model,omitempty"`
}

type Breakdown struct {
	Name          string      `json:"name"`
	Family        string      `json:"family,omitempty"`
	Tokens        int64       `json:"tokens"`
	Input         int64       `json:"input,omitempty"`
	Output        int64       `json:"output,omitempty"`
	Cached        int64       `json:"cached,omitempty"`
	CacheCreation int64       `json:"cache_creation,omitempty"`
	Reasoning     int64       `json:"reasoning,omitempty"`
	CostCents     int64       `json:"cost_cents"`
	Events        int         `json:"events"`
	Sessions      int         `json:"sessions,omitempty"`
	Messages      int         `json:"messages,omitempty"`
	UserMessages  int         `json:"user_messages,omitempty"`
	Via           []Breakdown `json:"via,omitempty"`
}

// SkillModelItem holds one model's share within a skill breakdown row.
type SkillModelItem struct {
	Name        string `json:"name"`
	Tokens      int64  `json:"tokens"`
	CostCents   int64  `json:"cost_cents,omitempty"`
	Invocations int64  `json:"invocations"`
}

// SkillItem holds one skill breakdown row. Tokens and cost are fanned out
// rather than apportioned: a bucket that touches three skills contributes its
// whole token count to each of them, so the skill totals deliberately exceed
// the period total. ActiveDays counts distinct calendar days with activity.
type SkillItem struct {
	Name        string           `json:"name"`
	Tokens      int64            `json:"tokens"`
	CostCents   int64            `json:"cost_cents"`
	Invocations int64            `json:"invocations"`
	ActiveDays  int              `json:"active_days"`
	Models      int              `json:"models"`
	ByModel     []SkillModelItem `json:"by_model,omitempty"`
}

type CountItem struct {
	Name    string      `json:"name"`
	Count   int64       `json:"count"`
	ByModel []CountItem `json:"by_model,omitempty"`
}

type periodDefinition struct {
	key        string
	rangeValue string
	label      string
	days       int
	all        bool
	step       time.Duration
	axisEnd    time.Time
}

var periodDefinitions = []periodDefinition{
	{key: "day", rangeValue: "1D", label: "Today", days: 1, step: time.Hour},
	{key: "week", rangeValue: "7D", label: "7 days", days: 7},
	{key: "month", rangeValue: "30D", label: "30 days", days: 30},
	{key: "all", rangeValue: "ALL", label: "All time", all: true},
}

var heatmapDefinition = periodDefinition{key: "heatmap", rangeValue: "365D", label: "365 days", days: HeatmapCellCount}

var datedModelSuffix = regexp.MustCompile(`-[0-9]{4}-[0-9]{2}-[0-9]{2}.*$`)

func Build(events []domain.UsageEvent, quotas []domain.QuotaCard, now time.Time, refresh *RefreshSummary) Snapshot {
	now = now.In(time.Local)
	snapshot := Snapshot{
		SchemaVersion: SnapshotSchemaVersion,
		GeneratedAt:   now.UTC(),
		Periods:       make(map[string]PeriodStats, len(periodDefinitions)),
		Sources:       buildSourceSummaries(events),
		Quotas:        append([]domain.QuotaCard(nil), quotas...),
		LastRefresh:   refresh,
	}
	for _, definition := range periodDefinitions {
		snapshot.Periods[definition.key] = buildPeriod(events, now, definition)
	}
	yearly := buildPeriod(events, now, heatmapDefinition)
	snapshot.Heatmap = yearly.Daily
	// Never turn gaps in legacy or partial snapshots into verified zeroes.
	complete := true
	if refresh != nil {
		for _, source := range refresh.Sources {
			if source.Error != "" {
				complete = false
			}
		}
	}
	if days := snapshot.Periods["all"].Daily; complete && len(days) > 0 {
		snapshot.HistoryFrom = days[0].Date
	}
	snapshot.HeatmapTopModel = topModelName(yearly.ByModel)
	return snapshot
}

// Windows are half-open instant intervals. Zero since means all history.
type window struct {
	since    time.Time
	until    time.Time
	hasSince bool
	hasUntil bool
}

func (w window) contains(timestamp time.Time) bool {
	if w.hasSince && timestamp.Before(w.since) {
		return false
	}
	if w.hasUntil && !timestamp.Before(w.until) {
		return false
	}
	return true
}

// localSince returns midnight, in the local zone, of the first calendar day in
// a window that spans `days` days including today.
func localSince(days int, now time.Time) time.Time {
	local := now.In(time.Local)
	anchor := local.AddDate(0, 0, -(days - 1))
	return time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 0, 0, 0, 0, local.Location())
}

// resolveWindows produces the current and previous windows for a period. A
// single-day period compares against the same wall-clock slice of yesterday;
// multi-day periods compare against the immediately preceding block of equal
// length. All-time has no comparison window, so its deltas are always zero.
func resolveWindows(definition periodDefinition, now time.Time) (current window, previous window, hasPrevious bool) {
	if definition.all {
		return window{}, window{}, false
	}
	since := localSince(definition.days, now)
	current = window{since: since, hasSince: true}
	if definition.days == 1 {
		return current, window{
			since:    since.AddDate(0, 0, -1),
			until:    now.AddDate(0, 0, -1),
			hasSince: true,
			hasUntil: true,
		}, true
	}
	return current, window{
		since:    since.AddDate(0, 0, -definition.days),
		until:    since,
		hasSince: true,
		hasUntil: true,
	}, true
}

func buildPeriod(events []domain.UsageEvent, now time.Time, definition periodDefinition) PeriodStats {
	current, previous, hasPrevious := resolveWindows(definition, now)
	current.until, current.hasUntil = now.Add(time.Nanosecond), true
	if definition.step > 0 {
		definition.axisEnd = current.since.AddDate(0, 0, 1)
	}
	return aggregate(events, definition, current, previous, hasPrevious, now.Location())
}

func aggregate(events []domain.UsageEvent, definition periodDefinition, current, previous window, hasPrevious bool, loc *time.Location) PeriodStats {
	dateKey := func(at time.Time) string { return at.In(loc).Format(time.DateOnly) }
	slotKey := func(at time.Time) string {
		return current.since.Add(at.Sub(current.since) / definition.step * definition.step).UTC().Format(time.RFC3339Nano)
	}

	stats := PeriodStats{
		Key:        definition.key,
		Range:      definition.rangeValue,
		Label:      definition.label,
		Daily:      []DailyPoint{},
		BySource:   []Breakdown{},
		ByModel:    []Breakdown{},
		ByProject:  []Breakdown{},
		Skills:     []SkillItem{},
		MCPTools:   []CountItem{},
		Totals:     totalsFor(events, current),
		Sessions:   0,
		EventCount: 0,
	}
	if current.hasSince {
		start := current.since
		stats.StartsAt = &start
	}

	models := newBreakdownSet()
	projects := newBreakdownSet()
	bucketBySource := newBreakdownSet()
	sessionBySource := newBreakdownSet()
	mcp := map[string]int64{}
	mcpByModel := map[string]map[string]int64{}
	skills := newSkillSet()
	daily := newTrendSet()
	hourly := newTrendSet()
	var pattern *rhythm
	if definition.key != heatmapDefinition.key {
		pattern = newRhythm(RhythmFilter{})
	}

	for _, event := range events {
		if !current.contains(event.Timestamp) {
			// AntiGravity stores long-lived conversations across days. Its last
			// message is a verified user/planner step, unlike activity or
			// housekeeping records in other sources. Count a resumed
			// conversation once without importing lifetime message totals.
			// Keep the established first-message rule for other agents.
			if event.RecordType == domain.UsageRecordSession && isAntigravityResumableSessionSource(event.Source) && event.LastMessageAt != nil && current.contains(*event.LastMessageAt) {
				stats.Sessions++
				sessionBySource.ensure(event.Source).Sessions++
				daily.session(dateKey(*event.LastMessageAt), 0, 0)
				if definition.step > 0 {
					hourly.session(slotKey(*event.LastMessageAt), 0, 0)
				}
			}
			continue
		}
		if event.RecordType == domain.UsageRecordSession {
			stats.Sessions++
			stats.Messages += event.MessageCount
			stats.UserMessages += event.UserMessageCount
			stats.DurationSeconds += event.DurationSeconds
			stats.ActiveSeconds += event.ActiveSeconds
			item := sessionBySource.ensure(event.Source)
			item.Sessions++
			item.Messages += event.MessageCount
			item.UserMessages += event.UserMessageCount
			daily.session(dateKey(event.Timestamp), event.MessageCount, event.UserMessageCount)
			if isAntigravityResumableSessionSource(event.Source) && event.LastMessageAt != nil &&
				current.contains(*event.LastMessageAt) && dateKey(*event.LastMessageAt) != dateKey(event.Timestamp) {
				daily.session(dateKey(*event.LastMessageAt), 0, 0)
			}
			if definition.step > 0 {
				hourly.session(slotKey(event.Timestamp), event.MessageCount, event.UserMessageCount)
			}
			continue
		}

		stats.EventCount++
		tokens := event.TotalTokens()
		if pattern != nil {
			pattern.record(&event, loc, tokens)
		}
		cost := event.EstimatedCostCents
		canonical := CanonicalModel(event.Model)
		modelName := canonical
		if modelName == "" {
			modelName = "unknown"
		}

		models.accumulateUsage(canonical, event.ModelFamily, event)
		projects.accumulate(event.Project, "", tokens, cost)
		bucketBySource.accumulate(event.Source, "", tokens, cost)
		for name, count := range event.MCPCounts {
			if strings.TrimSpace(name) == "" || count <= 0 {
				continue
			}
			mcp[name] += int64(count)
			perModel := mcpByModel[name]
			if perModel == nil {
				perModel = map[string]int64{}
				mcpByModel[name] = perModel
			}
			perModel[modelName] += int64(count)
		}
		skills.accumulate(event, dateKey(event.Timestamp))
		daily.bucket(dateKey(event.Timestamp), event, canonical)
		if definition.step > 0 {
			hourly.bucket(slotKey(event.Timestamp), event, canonical)
		}
	}

	if hasPrevious {
		stats.HasPrevious = true
		stats.PreviousTotals = totalsFor(events, previous)
		stats.DeltaTokensPercent = deltaPercent(float64(stats.Totals.Total), float64(stats.PreviousTotals.Total))
		stats.DeltaCostPercent = deltaPercent(centsToUSD(stats.Totals.CostCents), centsToUSD(stats.PreviousTotals.CostCents))
	}

	if pattern != nil {
		stats.ActivityHours = pattern.finish(current, loc)
	}
	stats.ByModel = models.sortedByTokens()
	stats.ByProject = projects.sortedByTokens()
	stats.BySource = decomposeSourceBreakdown(joinSourceBreakdown(bucketBySource, sessionBySource))
	stats.MCPTools = sortedMCPCounts(mcp, mcpByModel)
	stats.Skills = skills.sorted()
	if definition.step > 0 {
		for at := current.since; at.Before(definition.axisEnd); at = at.Add(definition.step) {
			stats.Daily = append(stats.Daily, hourly.finish(hourly.ensure(slotKey(at))))
		}
	} else {
		stats.Daily = daily.sorted()
	}
	return stats
}

func isAntigravityResumableSessionSource(source string) bool {
	return source == "antigravity" || source == "antigravity-cli" || source == "antigravity-ide"
}

func totalsFor(events []domain.UsageEvent, w window) TokenTotals {
	var totals TokenTotals
	for _, event := range events {
		if event.RecordType == domain.UsageRecordSession || !w.contains(event.Timestamp) {
			continue
		}
		totals.Input += event.InputTokens
		totals.Output += event.OutputTokens
		totals.Cached += event.CachedInputTokens
		totals.CacheCreation += event.CacheCreationInputTokens
		totals.Reasoning += event.ReasoningOutputTokens
		totals.Total += event.TotalTokens()
		totals.CostCents += event.EstimatedCostCents
	}
	return totals
}

func deltaPercent(current, previous float64) float64 {
	if previous <= 0 {
		return 0
	}
	return ((current - previous) / previous) * 100
}

func centsToUSD(cents int64) float64 {
	return float64(cents) / 100
}

// CanonicalModel folds dated snapshot suffixes so `claude-sonnet-4-5-20250929`
// and `claude-sonnet-4-5` share one breakdown row.
func CanonicalModel(value string) string {
	return datedModelSuffix.ReplaceAllString(strings.ToLower(strings.TrimSpace(value)), "")
}

func topModelName(models []Breakdown) string {
	for _, item := range models {
		name := strings.TrimSpace(item.Name)
		if name == "" || name == "unknown" || item.Tokens <= 0 {
			continue
		}
		return name
	}
	return ""
}

func buildSourceSummaries(events []domain.UsageEvent) []SourceSummary {
	bySource := map[string]SourceSummary{}
	for _, event := range events {
		summary := bySource[event.Source]
		summary.Source = event.Source
		summary.EventCount++
		if event.Timestamp.After(summary.LastEvent) {
			summary.LastEvent = event.Timestamp
		}
		bySource[event.Source] = summary
	}
	out := make([]SourceSummary, 0, len(bySource))
	for _, summary := range bySource {
		out = append(out, summary)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Source < out[j].Source
	})
	return out
}

type breakdownSet struct {
	items map[string]*Breakdown
	order []string
}

func newBreakdownSet() *breakdownSet {
	return &breakdownSet{items: map[string]*Breakdown{}}
}

func (s *breakdownSet) ensure(rawName string) *Breakdown {
	name := strings.TrimSpace(rawName)
	if name == "" {
		name = "unknown"
	}
	item := s.items[name]
	if item == nil {
		item = &Breakdown{Name: name}
		s.items[name] = item
		s.order = append(s.order, name)
	}
	return item
}

func (s *breakdownSet) accumulate(rawName, family string, tokens, costCents int64) {
	item := s.ensure(rawName)
	item.Tokens += tokens
	item.CostCents += costCents
	item.Events++
	if family = strings.TrimSpace(family); family > item.Family {
		item.Family = family
	}
}

func (s *breakdownSet) accumulateUsage(rawName, family string, event domain.UsageEvent) {
	item := s.ensure(rawName)
	item.Tokens += event.TotalTokens()
	item.Input += event.InputTokens
	item.Output += event.OutputTokens
	item.Cached += event.CachedInputTokens
	item.CacheCreation += event.CacheCreationInputTokens
	item.Reasoning += event.ReasoningOutputTokens
	item.CostCents += event.EstimatedCostCents
	item.Events++
	if family = strings.TrimSpace(family); family > item.Family {
		item.Family = family
	}
}

func (s *breakdownSet) sortedByTokens() []Breakdown {
	out := make([]Breakdown, 0, len(s.items))
	for _, name := range s.order {
		out = append(out, *s.items[name])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Tokens == out[j].Tokens {
			return out[i].Name < out[j].Name
		}
		return out[i].Tokens > out[j].Tokens
	})
	return out
}

// joinSourceBreakdown merges the token side and the session side of the tool
// breakdown. They are counted independently — a source can have sessions with
// no buckets or the reverse — so this is a full outer join on the source name.
func joinSourceBreakdown(buckets, sessions *breakdownSet) []Breakdown {
	merged := map[string]*Breakdown{}
	var order []string
	add := func(name string) *Breakdown {
		item := merged[name]
		if item == nil {
			item = &Breakdown{Name: name}
			merged[name] = item
			order = append(order, name)
		}
		return item
	}
	for _, name := range buckets.order {
		source := buckets.items[name]
		item := add(name)
		item.Tokens += source.Tokens
		item.CostCents += source.CostCents
		item.Events += source.Events
	}
	for _, name := range sessions.order {
		source := sessions.items[name]
		item := add(name)
		item.Sessions += source.Sessions
		item.Messages += source.Messages
		item.UserMessages += source.UserMessages
	}
	out := make([]Breakdown, 0, len(order))
	for _, name := range order {
		out = append(out, *merged[name])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Tokens != out[j].Tokens {
			return out[i].Tokens > out[j].Tokens
		}
		return out[i].Sessions > out[j].Sessions
	})
	return out
}

// splitSourceVia separates a composite `agent@wrapper` source. A leading or
// trailing separator is not a split point.
func splitSourceVia(source string) (base, via string) {
	if index := strings.IndexByte(source, '@'); index > 0 && index < len(source)-1 {
		return source[:index], source[index+1:]
	}
	return source, ""
}

// decomposeSourceBreakdown folds `agent@wrapper` rows into their base agent.
// The parent row carries the full volume including every wrapper, and each
// wrapper additionally appears as a nested entry.
func decomposeSourceBreakdown(rows []Breakdown) []Breakdown {
	byBase := map[string]*Breakdown{}
	var order []string
	for _, row := range rows {
		base, via := splitSourceVia(row.Name)
		item := byBase[base]
		if item == nil {
			item = &Breakdown{Name: base}
			byBase[base] = item
			order = append(order, base)
		}
		item.Tokens += row.Tokens
		item.CostCents += row.CostCents
		item.Events += row.Events
		item.Sessions += row.Sessions
		item.Messages += row.Messages
		item.UserMessages += row.UserMessages
		if item.Family == "" {
			item.Family = row.Family
		}
		if via != "" {
			item.Via = append(item.Via, Breakdown{
				Name:         via,
				Tokens:       row.Tokens,
				CostCents:    row.CostCents,
				Events:       row.Events,
				Sessions:     row.Sessions,
				Messages:     row.Messages,
				UserMessages: row.UserMessages,
			})
		}
	}
	out := make([]Breakdown, 0, len(order))
	for _, base := range order {
		item := byBase[base]
		sort.SliceStable(item.Via, func(i, j int) bool {
			if item.Via[i].Tokens != item.Via[j].Tokens {
				return item.Via[i].Tokens > item.Via[j].Tokens
			}
			return item.Via[i].Name < item.Via[j].Name
		})
		out = append(out, *item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Tokens != out[j].Tokens {
			return out[i].Tokens > out[j].Tokens
		}
		return out[i].Name < out[j].Name
	})
	return out
}

type skillAccumulator struct {
	item   SkillItem
	days   map[string]bool
	models map[string]*SkillModelItem
}

type skillSet struct {
	items map[string]*skillAccumulator
	order []string
}

func newSkillSet() *skillSet {
	return &skillSet{items: map[string]*skillAccumulator{}}
}

func (s *skillSet) accumulate(event domain.UsageEvent, day string) {
	if len(event.Skills) == 0 {
		return
	}
	tokens := event.TotalTokens()
	modelName := CanonicalModel(event.Model)
	if modelName == "" {
		modelName = "unknown"
	}
	for _, rawName := range event.Skills {
		name := strings.TrimSpace(rawName)
		if name == "" {
			continue
		}
		entry := s.items[name]
		if entry == nil {
			entry = &skillAccumulator{
				item:   SkillItem{Name: name},
				days:   map[string]bool{},
				models: map[string]*SkillModelItem{},
			}
			s.items[name] = entry
			s.order = append(s.order, name)
		}
		attributed, cost := tokens, event.EstimatedCostCents
		if exact, ok := event.SkillTokens[name]; ok && tokens > 0 {
			attributed = min(tokens, max(int64(0), exact))
			cost = int64(float64(cost)*float64(attributed)/float64(tokens) + 0.5)
		}
		invocations := int64(event.SkillCounts[name])
		entry.item.Tokens += attributed
		entry.item.CostCents += cost
		entry.item.Invocations += invocations
		entry.days[day] = true
		modelEntry := entry.models[modelName]
		if modelEntry == nil {
			modelEntry = &SkillModelItem{Name: modelName}
			entry.models[modelName] = modelEntry
		}
		modelEntry.Tokens += attributed
		modelEntry.CostCents += cost
		modelEntry.Invocations += invocations
	}
}

func (s *skillSet) sorted() []SkillItem {
	out := make([]SkillItem, 0, len(s.items))
	for _, name := range s.order {
		entry := s.items[name]
		entry.item.ActiveDays = len(entry.days)
		entry.item.Models = len(entry.models)
		byModel := make([]SkillModelItem, 0, len(entry.models))
		for _, item := range entry.models {
			byModel = append(byModel, *item)
		}
		sort.SliceStable(byModel, func(i, j int) bool {
			if byModel[i].Tokens != byModel[j].Tokens {
				return byModel[i].Tokens > byModel[j].Tokens
			}
			if byModel[i].Invocations != byModel[j].Invocations {
				return byModel[i].Invocations > byModel[j].Invocations
			}
			return byModel[i].Name < byModel[j].Name
		})
		entry.item.ByModel = byModel
		out = append(out, entry.item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Tokens != out[j].Tokens {
			return out[i].Tokens > out[j].Tokens
		}
		if out[i].Invocations != out[j].Invocations {
			return out[i].Invocations > out[j].Invocations
		}
		return out[i].Name < out[j].Name
	})
	return out
}

type trendAccumulator struct {
	point       DailyPoint
	modelTokens map[string]int64
}

type trendSet struct {
	points map[string]*trendAccumulator
}

func newTrendSet() *trendSet {
	return &trendSet{points: map[string]*trendAccumulator{}}
}

func (t *trendSet) ensure(key string) *trendAccumulator {
	entry := t.points[key]
	if entry == nil {
		entry = &trendAccumulator{
			point:       DailyPoint{Date: key},
			modelTokens: map[string]int64{},
		}
		t.points[key] = entry
	}
	return entry
}

func (t *trendSet) bucket(key string, event domain.UsageEvent, canonicalModel string) {
	entry := t.ensure(key)
	entry.point.Tokens += event.TotalTokens()
	entry.point.Input += event.InputTokens
	entry.point.Output += event.OutputTokens
	entry.point.Cached += event.CachedInputTokens
	entry.point.CacheCreation += event.CacheCreationInputTokens
	entry.point.Reasoning += event.ReasoningOutputTokens
	entry.point.CostCents += event.EstimatedCostCents
	if canonicalModel != "" {
		entry.modelTokens[canonicalModel] += event.TotalTokens()
	}
}

func (t *trendSet) session(key string, messages, userMessages int) {
	entry := t.ensure(key)
	entry.point.Sessions++
	entry.point.Messages += messages
	entry.point.UserMessages += userMessages
}

func (t *trendSet) finish(entry *trendAccumulator) DailyPoint {
	point := entry.point
	point.TopModel = topModelForTrend(entry.modelTokens)
	return point
}

// Keep dates with sessions even if the tool did not report token usage.
func (t *trendSet) sorted() []DailyPoint {
	out := make([]DailyPoint, 0, len(t.points))
	for _, entry := range t.points {
		out = append(out, t.finish(entry))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Date < out[j].Date
	})
	return out
}

func topModelForTrend(modelTokens map[string]int64) string {
	best := ""
	var bestTokens int64
	for name, tokens := range modelTokens {
		if tokens > bestTokens || (tokens == bestTokens && best != "" && name < best) {
			best, bestTokens = name, tokens
		}
	}
	return best
}

func sortedMCPCounts(input map[string]int64, byModel map[string]map[string]int64) []CountItem {
	out := make([]CountItem, 0, len(input))
	for name, count := range input {
		if strings.TrimSpace(name) == "" || count <= 0 {
			continue
		}
		out = append(out, CountItem{
			Name:    name,
			Count:   count,
			ByModel: sortedCounts(byModel[name]),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count == out[j].Count {
			return out[i].Name < out[j].Name
		}
		return out[i].Count > out[j].Count
	})
	return out
}

func sortedCounts(input map[string]int64) []CountItem {
	out := make([]CountItem, 0, len(input))
	for name, count := range input {
		if strings.TrimSpace(name) == "" || count <= 0 {
			continue
		}
		out = append(out, CountItem{Name: name, Count: count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count == out[j].Count {
			return out[i].Name < out[j].Name
		}
		return out[i].Count > out[j].Count
	})
	return out
}
