package menubar

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/analytics"
	"github.com/decade-app/decade/internal/domain"
)

const (
	topModelRange = "7D"
	activityRange = "1D"
	heatmapRange  = "365D"
)

type Snapshot struct {
	GeneratedAt        string      `json:"generated_at"`
	Title              Title       `json:"title"`
	Tokens             *Tokens     `json:"tokens,omitempty"`
	TopModel           *TopModel   `json:"top_model,omitempty"`
	Activity           *Activity   `json:"activity,omitempty"`
	Analytics          *Analytics  `json:"analytics,omitempty"`
	Heatmap            *Heatmap    `json:"heatmap,omitempty"`
	Plans              []PlanCard  `json:"plans"`
	Errors             []ErrorItem `json:"errors,omitempty"`
	APIBase            string      `json:"api_base,omitempty"`
	Settings           Settings    `json:"settings"`
	ReportStatus       string      `json:"report_status,omitempty"`
	ReportMessage      string      `json:"report_message,omitempty"`
	ReportRetryAfterMS int         `json:"report_retry_after_ms,omitempty"`
}

type Title struct {
	Mode       string `json:"mode"`
	WidthMode  string `json:"width_mode"`
	Text       string `json:"text"`
	Tooltip    string `json:"tooltip"`
	Stale      bool   `json:"stale,omitempty"`
	ErrorShort string `json:"error_short,omitempty"`
}

type Tokens struct {
	Today     TokenWindow `json:"today"`
	SevenDay  TokenWindow `json:"seven_day"`
	AllTime   TokenWindow `json:"all_time"`
	UpdatedAt string      `json:"updated_at,omitempty"`
}

type TokenWindow struct {
	Tokens      int64   `json:"tokens"`
	Display     string  `json:"display"`
	CostUSD     float64 `json:"cost_usd"`
	CostDisplay string  `json:"cost_display,omitempty"`
}

type TopModel struct {
	Model        string  `json:"model"`
	Display      string  `json:"display"`
	Family       string  `json:"family,omitempty"`
	Range        string  `json:"range"`
	Tokens       int64   `json:"tokens"`
	TokenDisplay string  `json:"token_display,omitempty"`
	CostUSD      float64 `json:"cost_usd,omitempty"`
	CostDisplay  string  `json:"cost_display,omitempty"`
}

type Activity struct {
	Range           string `json:"range"`
	Sessions        int    `json:"sessions"`
	SessionsDisplay string `json:"sessions_display"`
	Messages        int    `json:"messages"`
	MessagesDisplay string `json:"messages_display"`
}

type Analytics struct {
	Range               string                     `json:"range"`
	FetchedAt           string                     `json:"fetched_at,omitempty"`
	Stats               AnalyticsStats             `json:"stats"`
	Models              []BreakdownItem            `json:"models,omitempty"`
	Tools               []BreakdownItem            `json:"tools,omitempty"`
	MCP                 []BreakdownItem            `json:"mcp,omitempty"`
	Skills              []BreakdownItem            `json:"skills,omitempty"`
	Daily               []TrendPoint               `json:"daily,omitempty"`
	Periods             map[string]AnalyticsPeriod `json:"periods,omitempty"`
	ActiveMCPServers    int                        `json:"active_mcp_servers,omitempty"`
	InstalledMCPServers int                        `json:"installed_mcp_servers,omitempty"`
}

type AnalyticsPeriod struct {
	Range               string          `json:"range"`
	Stats               AnalyticsStats  `json:"stats"`
	Models              []BreakdownItem `json:"models,omitempty"`
	Tools               []BreakdownItem `json:"tools,omitempty"`
	MCP                 []BreakdownItem `json:"mcp,omitempty"`
	Skills              []BreakdownItem `json:"skills,omitempty"`
	Daily               []TrendPoint    `json:"daily,omitempty"`
	ActiveMCPServers    int             `json:"active_mcp_servers,omitempty"`
	InstalledMCPServers int             `json:"installed_mcp_servers,omitempty"`
}

type AnalyticsStats struct {
	Tokens              int64   `json:"tokens"`
	TokenDisplay        string  `json:"token_display"`
	CostUSD             float64 `json:"cost_usd"`
	CostDisplay         string  `json:"cost_display"`
	ReasoningTokens     int64   `json:"reasoning_tokens,omitempty"`
	UserMessages        int     `json:"user_messages,omitempty"`
	InputTokens         int64   `json:"input_tokens"`
	InputDisplay        string  `json:"input_display"`
	OutputTokens        int64   `json:"output_tokens"`
	OutputDisplay       string  `json:"output_display"`
	CachedTokens        int64   `json:"cached_tokens"`
	CachedDisplay       string  `json:"cached_display"`
	CacheCreationTokens int64   `json:"cache_creation_tokens,omitempty"`
	CacheTotalTokens    int64   `json:"cache_total_tokens,omitempty"`
	CacheTotalDisplay   string  `json:"cache_total_display,omitempty"`
	NewTokens           int64   `json:"new_tokens,omitempty"`
	NewDisplay          string  `json:"new_display,omitempty"`
	CachePercent        float64 `json:"cache_percent,omitempty"`
	NewPercent          float64 `json:"new_percent,omitempty"`
	DeltaTokensPercent  float64 `json:"delta_tokens_percent,omitempty"`
	DeltaCostPercent    float64 `json:"delta_cost_percent,omitempty"`
	Sessions            int     `json:"sessions"`
	SessionDisplay      string  `json:"session_display"`
	Messages            int     `json:"messages"`
	MessageDisplay      string  `json:"message_display"`
}

type TrendPoint struct {
	Date                string  `json:"date"`
	Tokens              int64   `json:"tokens"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	CacheTokens         int64   `json:"cache_tokens"`
	CachedTokens        int64   `json:"cached_tokens,omitempty"`
	CacheCreationTokens int64   `json:"cache_creation_tokens,omitempty"`
	TokenDisplay        string  `json:"token_display"`
	CostUSD             float64 `json:"cost_usd"`
	CostDisplay         string  `json:"cost_display"`
	Sessions            int     `json:"sessions,omitempty"`
	Messages            int     `json:"messages,omitempty"`
	MessageDisplay      string  `json:"message_display,omitempty"`
}

type BreakdownItem struct {
	Name         string  `json:"name"`
	DisplayName  string  `json:"display_name"`
	Family       string  `json:"family,omitempty"`
	Tokens       int64   `json:"tokens"`
	TokenDisplay string  `json:"token_display"`
	CostUSD      float64 `json:"cost_usd,omitempty"`
	CostDisplay  string  `json:"cost_display,omitempty"`
	Priced       *bool   `json:"priced,omitempty"`
	Count        int64   `json:"count,omitempty"`
	CountDisplay string  `json:"count_display,omitempty"`
	Share        float64 `json:"share"`
}

type Heatmap struct {
	Range      string       `json:"range"`
	FetchedAt  string       `json:"fetched_at,omitempty"`
	AgeSeconds int          `json:"age_seconds,omitempty"`
	Stale      bool         `json:"stale,omitempty"`
	Cached     bool         `json:"cached,omitempty"`
	Days       []HeatmapDay `json:"days"`
}

type HeatmapDay struct {
	Date         string  `json:"date"`
	Tokens       int64   `json:"tokens"`
	TokenDisplay string  `json:"token_display"`
	CostUSD      float64 `json:"cost_usd"`
	CostDisplay  string  `json:"cost_display"`
	Model        string  `json:"model,omitempty"`
	ModelDisplay string  `json:"model_display,omitempty"`
	Level        int     `json:"level"`
}

type PlanCard struct {
	Provider          string      `json:"provider"`
	DisplayName       string      `json:"display_name"`
	Status            string      `json:"status"`
	Source            string      `json:"source,omitempty"`
	SourceState       string      `json:"source_state,omitempty"`
	FetchedAt         string      `json:"fetched_at,omitempty"`
	AgeSeconds        int         `json:"age_seconds,omitempty"`
	Stale             bool        `json:"stale,omitempty"`
	Cached            bool        `json:"cached,omitempty"`
	Account           string      `json:"account,omitempty"`
	Plan              string      `json:"plan,omitempty"`
	Beta              bool        `json:"beta,omitempty"`
	Quotas            []PlanQuota `json:"quotas,omitempty"`
	Detail            string      `json:"detail,omitempty"`
	UnsupportedReason string      `json:"unsupported_reason,omitempty"`
}

type PlanQuota struct {
	Key              string    `json:"key"`
	Label            string    `json:"label"`
	UsedPercent      float64   `json:"used_percent"`
	RemainingPercent float64   `json:"remaining_percent"`
	ResetsAt         string    `json:"resets_at,omitempty"`
	Stale            bool      `json:"stale,omitempty"`
	Source           string    `json:"source,omitempty"`
	SourceState      string    `json:"source_state,omitempty"`
	FetchedAt        string    `json:"fetched_at,omitempty"`
	AgeSeconds       int       `json:"age_seconds,omitempty"`
	Trend            []float64 `json:"trend,omitempty"`
	UsedDisplay      string    `json:"used_display,omitempty"`
	RemainingDisplay string    `json:"remaining_display,omitempty"`
}

type ErrorItem struct {
	Source  string `json:"source"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

func Build(source analytics.Snapshot, settings Settings, apiBase string) Snapshot {
	generated := source.GeneratedAt
	if generated.IsZero() {
		generated = time.Now().UTC()
	}
	day := source.Periods["day"]
	week := source.Periods["week"]
	all := source.Periods["all"]

	installedMCPServers := loadInstalledClaudeMCPServers()
	periods := map[string]AnalyticsPeriod{
		"day":   convertPeriod(day, len(installedMCPServers)),
		"week":  convertPeriod(week, len(installedMCPServers)),
		"month": convertPeriod(source.Periods["month"], len(installedMCPServers)),
		"all":   convertPeriod(all, len(installedMCPServers)),
	}
	weekPeriod := periods["week"]
	dayPeriod := periods["day"]

	plans := convertPlans(source.Quotas, generated)
	snapshot := Snapshot{
		GeneratedAt: generated.Format(time.RFC3339),
		Title: Title{
			Mode:      settingString(settings, "title_mode", "token"),
			WidthMode: settingString(settings, "width_mode", "short"),
			Text:      buildTitle(day, week, all, plans, settings),
			Tooltip:   "Toki · Local AI activity",
		},
		Tokens: &Tokens{
			Today:     tokenWindow(day.Totals),
			SevenDay:  tokenWindow(week.Totals),
			AllTime:   tokenWindow(all.Totals),
			UpdatedAt: generated.Format(time.RFC3339),
		},
		Activity: &Activity{
			Range:           activityRange,
			Sessions:        dayPeriod.Stats.Sessions,
			SessionsDisplay: dayPeriod.Stats.SessionDisplay,
			Messages:        dayPeriod.Stats.Messages,
			MessagesDisplay: dayPeriod.Stats.MessageDisplay,
		},
		Plans:        plans,
		APIBase:      apiBase,
		Settings:     settings.Clone(),
		ReportStatus: "success",
	}
	snapshot.Analytics = &Analytics{
		Range:               weekPeriod.Range,
		FetchedAt:           snapshot.GeneratedAt,
		Stats:               weekPeriod.Stats,
		Models:              weekPeriod.Models,
		Tools:               weekPeriod.Tools,
		MCP:                 weekPeriod.MCP,
		Skills:              weekPeriod.Skills,
		Daily:               weekPeriod.Daily,
		Periods:             periods,
		ActiveMCPServers:    weekPeriod.ActiveMCPServers,
		InstalledMCPServers: len(installedMCPServers),
	}
	snapshot.TopModel = topModelFromPeriod(weekPeriod)
	snapshot.Heatmap = buildHeatmap(source.Heatmap, source.HeatmapTopModel, generated)
	for _, plan := range snapshot.Plans {
		if plan.Status == "error" && plan.Detail != "" {
			snapshot.Errors = append(snapshot.Errors, ErrorItem{
				Source: plan.Provider, Code: "temporary_unavailable", Message: plan.Detail,
			})
		}
	}
	return snapshot
}

func buildTitle(day, week, all analytics.PeriodStats, plans []PlanCard, settings Settings) string {
	tokenMetric := func(metric string) string {
		switch metric {
		case "seven_day_tokens":
			return formatTokenCount(week.Totals.Total)
		case "all_time_tokens":
			return formatTokenCount(all.Totals.Total)
		case "today_cost":
			return formatCost(centsToUSD(day.Totals.CostCents))
		case "seven_day_cost":
			return formatCost(centsToUSD(week.Totals.CostCents))
		default:
			return formatTokenCount(day.Totals.Total)
		}
	}
	tokenTitle := func() string {
		if settingString(settings, "width_mode", "short") != "long" {
			return tokenMetric(settingString(settings, "token_short_metric", "today_tokens"))
		}
		raw, _ := settings["token_long_metrics"].([]any)
		values := make([]string, 0, len(raw))
		for _, item := range raw {
			if metric, ok := item.(string); ok {
				values = append(values, tokenMetric(metric))
			}
		}
		if len(values) == 0 {
			values = []string{formatTokenCount(day.Totals.Total), formatTokenCount(week.Totals.Total)}
		}
		return strings.Join(values, " · ")
	}
	switch settingString(settings, "title_mode", "token") {
	case "icon_only":
		return ""
	case "plan":
		return firstNonEmpty(buildPlanTitle(plans, settings), "—")
	case "combined":
		if quotaTitle := buildPlanTitle(plans, settings); quotaTitle != "" {
			return tokenTitle() + " · " + quotaTitle
		}
		return tokenTitle()
	case "alerts":
		threshold := float64(clampInteger(settings["warning_percent"], 1, 99, 70))
		visible, hasVisible := settings["visible_providers"].([]any)
		visibleSet := make(map[string]bool, len(visible))
		for _, item := range visible {
			if name, ok := item.(string); ok {
				visibleSet[providerID(name)] = true
			}
		}
		alerts := 0
		for _, plan := range plans {
			if plan.Status != "supported" {
				continue
			}
			if hasVisible && !visibleSet[plan.Provider] {
				continue
			}
			for _, quota := range plan.Quotas {
				if quota.UsedPercent >= threshold {
					alerts++
				}
			}
		}
		if alerts == 0 {
			return "✓"
		}
		return fmt.Sprintf("%d alerts", alerts)
	default:
		return tokenTitle()
	}
}

func convertPeriod(source analytics.PeriodStats, installedMCPServers int) AnalyticsPeriod {
	mcp := convertMCP(source.MCPTools)
	activeServers := map[string]bool{}
	for _, item := range mcp {
		if name := domain.NormalizeName(item.Name); name != "" {
			activeServers[name] = true
		}
	}
	return AnalyticsPeriod{
		Range:               source.Range,
		Stats:               convertStats(source),
		Models:              convertModels(source.ByModel),
		Tools:               convertTools(source.BySource),
		MCP:                 mcp,
		Skills:              convertSkills(source.Skills),
		Daily:               convertDaily(source.Daily),
		ActiveMCPServers:    len(activeServers),
		InstalledMCPServers: installedMCPServers,
	}
}

func convertStats(source analytics.PeriodStats) AnalyticsStats {
	messages := source.Messages
	if messages == 0 {
		messages = source.UserMessages
	}
	cacheTotal := source.Totals.Cached + source.Totals.CacheCreation
	if cacheTotal < 0 {
		cacheTotal = 0
	}
	total := source.Totals.Total
	newTokens := total - cacheTotal
	if newTokens < 0 {
		newTokens = 0
	}
	cachePercent := ratioPercent(cacheTotal, total)
	newPercent := 0.0
	if total > 0 {
		newPercent = 100 - cachePercent
	}
	cost := centsToUSD(source.Totals.CostCents)
	return AnalyticsStats{
		Tokens:              total,
		TokenDisplay:        formatTokenCount(total),
		CostUSD:             cost,
		CostDisplay:         formatCost(cost),
		ReasoningTokens:     source.Totals.Reasoning,
		UserMessages:        source.UserMessages,
		InputTokens:         source.Totals.Input,
		InputDisplay:        formatTokenCount(source.Totals.Input),
		OutputTokens:        source.Totals.Output,
		OutputDisplay:       formatTokenCount(source.Totals.Output),
		CachedTokens:        source.Totals.Cached,
		CachedDisplay:       formatTokenCount(source.Totals.Cached),
		CacheCreationTokens: source.Totals.CacheCreation,
		CacheTotalTokens:    cacheTotal,
		CacheTotalDisplay:   formatTokenCount(cacheTotal),
		NewTokens:           newTokens,
		NewDisplay:          formatTokenCount(newTokens),
		CachePercent:        cachePercent,
		NewPercent:          newPercent,
		DeltaTokensPercent:  source.DeltaTokensPercent,
		DeltaCostPercent:    source.DeltaCostPercent,
		Sessions:            source.Sessions,
		SessionDisplay:      formatCount(int64(source.Sessions)),
		Messages:            messages,
		MessageDisplay:      formatCount(int64(messages)),
	}
}

func convertModels(source []analytics.Breakdown) []BreakdownItem {
	var total int64
	for _, item := range source {
		if item.Tokens > 0 {
			total += item.Tokens
		}
	}
	out := make([]BreakdownItem, 0, len(source))
	for _, item := range source {
		name := strings.TrimSpace(item.Name)
		if name == "" || item.Tokens <= 0 {
			continue
		}
		cost := centsToUSD(item.CostCents)
		out = append(out, BreakdownItem{
			Name:         name,
			DisplayName:  compactModelDisplay(name),
			Family:       strings.TrimSpace(item.Family),
			Tokens:       item.Tokens,
			TokenDisplay: formatTokenCount(item.Tokens),
			CostUSD:      cost,
			CostDisplay:  formatCost(cost),
			Share:        ratioPercent(item.Tokens, total),
		})
	}
	return out
}

// convertTools ranks agents by session count, not tokens: the popover's tool
// list answers "what did I use" rather than "what burned tokens".
func convertTools(source []analytics.Breakdown) []BreakdownItem {
	var totalSessions int64
	for _, item := range source {
		if item.Sessions > 0 {
			totalSessions += int64(item.Sessions)
		}
	}
	out := make([]BreakdownItem, 0, len(source))
	for _, item := range source {
		name := strings.TrimSpace(item.Name)
		count := int64(item.Sessions)
		if name == "" || (item.Tokens <= 0 && count <= 0) {
			continue
		}
		cost := centsToUSD(item.CostCents)
		out = append(out, BreakdownItem{
			Name:         name,
			DisplayName:  name,
			Tokens:       item.Tokens,
			TokenDisplay: formatTokenCount(item.Tokens),
			CostUSD:      cost,
			CostDisplay:  formatCost(cost),
			Count:        count,
			CountDisplay: formatBreakdownCount(count),
			Share:        ratioPercent(count, totalSessions),
		})
	}
	return out
}

func convertSkills(source []analytics.SkillItem) []BreakdownItem {
	counts := make([]int64, len(source))
	var totalCount int64
	for index, item := range source {
		count := item.Invocations
		if count <= 0 {
			count = int64(item.ActiveDays)
		}
		counts[index] = count
		if count > 0 {
			totalCount += count
		}
	}
	out := make([]BreakdownItem, 0, len(source))
	for index, item := range source {
		name := strings.TrimSpace(item.Name)
		count := counts[index]
		if name == "" || (item.Tokens <= 0 && count <= 0) {
			continue
		}
		cost := centsToUSD(item.CostCents)
		out = append(out, BreakdownItem{
			Name:         name,
			DisplayName:  name,
			Tokens:       item.Tokens,
			TokenDisplay: formatTokenCount(item.Tokens),
			CostUSD:      cost,
			CostDisplay:  formatCost(cost),
			Count:        count,
			CountDisplay: formatBreakdownCount(count),
			Share:        ratioPercent(count, totalCount),
		})
	}
	return out
}

func convertMCP(source []analytics.CountItem) []BreakdownItem {
	var totalCount int64
	for _, item := range source {
		if strings.TrimSpace(item.Name) == "" || item.Count <= 0 {
			continue
		}
		totalCount += item.Count
	}
	out := make([]BreakdownItem, 0, len(source))
	for _, item := range source {
		name := strings.TrimSpace(item.Name)
		if name == "" || item.Count <= 0 {
			continue
		}
		out = append(out, BreakdownItem{
			Name:         name,
			DisplayName:  name,
			Count:        item.Count,
			CountDisplay: formatBreakdownCount(item.Count),
			Share:        ratioPercent(item.Count, totalCount),
		})
	}
	return out
}

func convertDaily(source []analytics.DailyPoint) []TrendPoint {
	out := make([]TrendPoint, 0, len(source))
	for _, item := range source {
		cache := item.Cached + item.CacheCreation
		if cache < 0 {
			cache = 0
		}
		cost := centsToUSD(item.CostCents)
		out = append(out, TrendPoint{
			Date:                item.Date,
			Tokens:              item.Tokens,
			InputTokens:         item.Input,
			OutputTokens:        item.Output,
			CacheTokens:         cache,
			CachedTokens:        item.Cached,
			CacheCreationTokens: item.CacheCreation,
			TokenDisplay:        formatTokenCount(item.Tokens),
			CostUSD:             cost,
			CostDisplay:         formatCost(cost),
			Sessions:            item.Sessions,
			Messages:            item.Messages,
			MessageDisplay:      formatCount(int64(item.Messages)),
		})
	}
	return out
}

func topModelFromPeriod(period AnalyticsPeriod) *TopModel {
	if len(period.Models) == 0 {
		return nil
	}
	item := period.Models[0]
	if item.Name == "" || item.Tokens <= 0 {
		return nil
	}
	display := item.DisplayName
	if display == "" {
		display = compactModelDisplay(item.Name)
	}
	rangeValue := period.Range
	if rangeValue == "" {
		rangeValue = topModelRange
	}
	return &TopModel{
		Model:        item.Name,
		Display:      display,
		Family:       item.Family,
		Range:        rangeValue,
		Tokens:       item.Tokens,
		TokenDisplay: item.TokenDisplay,
		CostUSD:      item.CostUSD,
		CostDisplay:  item.CostDisplay,
	}
}

func convertPlans(source []domain.QuotaCard, generated time.Time) []PlanCard {
	out := make([]PlanCard, 0, len(source))
	for _, item := range source {
		card := PlanCard{
			Provider:          providerID(item.Provider),
			DisplayName:       item.DisplayName,
			Status:            planStatus(item.Status),
			Source:            item.Source,
			SourceState:       item.SourceState,
			Account:           item.Account,
			Plan:              item.Plan,
			Detail:            item.Detail,
			Beta:              item.Beta,
			UnsupportedReason: item.UnsupportedReason,
			Stale:             item.Stale,
			Cached:            item.Stale,
			Quotas:            []PlanQuota{},
		}
		if card.SourceState == "" {
			card.SourceState = "confirmed"
		}
		if item.FetchedAt != nil {
			card.FetchedAt = item.FetchedAt.Format(time.RFC3339)
			card.AgeSeconds = ageSeconds(generated, *item.FetchedAt)
		}
		if item.Stale {
			card.SourceState = "stale"
		}
		if item.Status == domain.QuotaStatusUnsupported && card.UnsupportedReason == "" {
			card.UnsupportedReason = item.Detail
		}
		for _, quota := range item.Quotas {
			value := PlanQuota{
				Key:              quota.Key,
				Label:            quota.Label,
				UsedPercent:      clampPercent(quota.UsedPercent),
				RemainingPercent: clampPercent(quota.RemainingPercent),
				Stale:            item.Stale || quota.Stale,
				Source:           firstNonEmpty(quota.Source, item.Source),
				SourceState:      firstNonEmpty(quota.SourceState, card.SourceState),
				FetchedAt:        card.FetchedAt,
				AgeSeconds:       quota.AgeSeconds,
				Trend:            append([]float64(nil), quota.Trend...),
				UsedDisplay:      fmt.Sprintf("%.0f%%", clampPercent(quota.UsedPercent)),
				RemainingDisplay: fmt.Sprintf("%.0f%%", clampPercent(quota.RemainingPercent)),
			}
			if quota.ResetsAt != nil {
				value.ResetsAt = quota.ResetsAt.Format(time.RFC3339)
			}
			if quota.FetchedAt != nil {
				value.FetchedAt = quota.FetchedAt.Format(time.RFC3339)
			}
			if value.AgeSeconds == 0 {
				value.AgeSeconds = card.AgeSeconds
			}
			card.Quotas = append(card.Quotas, value)
		}
		out = append(out, card)
	}
	return out
}

// buildHeatmap lays the yearly trend onto a fixed 365-cell grid ending today.
// Intensity is relative to the user's own busiest day in that window.
func buildHeatmap(points []analytics.DailyPoint, fallbackModel string, generated time.Time) *Heatmap {
	byDate := make(map[string]analytics.DailyPoint, len(points))
	var maxTokens int64
	for _, point := range points {
		key := strings.TrimSpace(point.Date)
		if key == "" {
			continue
		}
		if existing, ok := byDate[key]; ok {
			point.Tokens += existing.Tokens
			point.CostCents += existing.CostCents
			if strings.TrimSpace(point.TopModel) == "" {
				point.TopModel = existing.TopModel
			}
		}
		byDate[key] = point
		if point.Tokens > maxTokens {
			maxTokens = point.Tokens
		}
	}

	local := generated.In(time.Local)
	end := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	start := end.AddDate(0, 0, -(analytics.HeatmapCellCount - 1))
	days := make([]HeatmapDay, 0, analytics.HeatmapCellCount)
	for index := 0; index < analytics.HeatmapCellCount; index++ {
		key := start.AddDate(0, 0, index).Format("2006-01-02")
		point := byDate[key]
		model := strings.TrimSpace(point.TopModel)
		if model == "" && point.Tokens > 0 {
			model = strings.TrimSpace(fallbackModel)
		}
		cost := centsToUSD(point.CostCents)
		days = append(days, HeatmapDay{
			Date:         key,
			Tokens:       point.Tokens,
			TokenDisplay: formatTokenCount(point.Tokens),
			CostUSD:      cost,
			CostDisplay:  formatCost(cost),
			Model:        model,
			ModelDisplay: compactModelDisplay(model),
			Level:        heatLevel(point.Tokens, maxTokens),
		})
	}
	return &Heatmap{
		Range:     heatmapRange,
		FetchedAt: generated.Format(time.RFC3339),
		Days:      days,
	}
}

func loadInstalledClaudeMCPServers() map[string]bool {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return map[string]bool{}
	}
	return readInstalledClaudeMCPServers(filepath.Join(home, ".claude.json"))
}

func readInstalledClaudeMCPServers(path string) map[string]bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return map[string]bool{}
	}
	var config struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
		Projects   map[string]struct {
			MCPServers map[string]json.RawMessage `json:"mcpServers"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		return map[string]bool{}
	}
	out := map[string]bool{}
	for name := range config.MCPServers {
		if server := domain.NormalizeName(name); server != "" {
			out[server] = true
		}
	}
	for _, project := range config.Projects {
		for name := range project.MCPServers {
			if server := domain.NormalizeName(name); server != "" {
				out[server] = true
			}
		}
	}
	return out
}

func tokenWindow(totals analytics.TokenTotals) TokenWindow {
	cost := centsToUSD(totals.CostCents)
	return TokenWindow{
		Tokens: totals.Total, Display: formatTokenCount(totals.Total),
		CostUSD: cost, CostDisplay: formatCost(cost),
	}
}

func providerID(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "claude", "claude-code", "claude_code":
		return "claude_code"
	case "kimi", "kimi-code":
		return "kimi_code"
	default:
		return strings.ReplaceAll(value, "-", "_")
	}
}

func planStatus(value string) string {
	switch value {
	case domain.QuotaStatusAvailable:
		return "supported"
	case domain.QuotaStatusNotConfigured:
		return "not_configured"
	case domain.QuotaStatusUnsupported:
		return "unsupported_api_key"
	case domain.QuotaStatusError:
		return "error"
	default:
		return value
	}
}

// compactModelDisplay shortens a canonical model id for the narrow popover
// column: the vendor prefix collapses and dashes become spaces for the vendors
// whose names read as prose.
func compactModelDisplay(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	replacer := strings.NewReplacer(
		"gpt-", "gpt",
		"claude-", "claude ",
		"gemini-", "gemini ",
		"-latest", "",
	)
	out := replacer.Replace(name)
	if strings.HasPrefix(out, "claude ") || strings.HasPrefix(out, "gemini ") {
		out = strings.ReplaceAll(out, "-", " ")
	}
	return out
}

func formatTokenCount(value int64) string {
	switch {
	case value >= 999_950_000:
		return fmt.Sprintf("%.1fB", float64(value)/1_000_000_000)
	case value >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(value)/1_000_000)
	case value >= 1_000:
		return fmt.Sprintf("%.1fK", float64(value)/1_000)
	default:
		return fmt.Sprintf("%d", value)
	}
}

// formatCount renders session and message tallies with lowercase suffixes,
// which is what the activity row and the stats block use.
func formatCount(value int64) string {
	switch {
	case value >= 1_000_000:
		return fmt.Sprintf("%.1fm", float64(value)/1_000_000)
	case value >= 1_000:
		return fmt.Sprintf("%.1fk", float64(value)/1_000)
	default:
		return fmt.Sprintf("%d", value)
	}
}

// formatBreakdownCount renders the per-row counters in the tool, skill and MCP
// lists, which use uppercase suffixes and a plain billion threshold.
func formatBreakdownCount(value int64) string {
	switch {
	case value >= 1_000_000_000:
		return fmt.Sprintf("%.1fB", float64(value)/1_000_000_000)
	case value >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(value)/1_000_000)
	case value >= 1_000:
		return fmt.Sprintf("%.1fK", float64(value)/1_000)
	default:
		return fmt.Sprintf("%d", value)
	}
}

func centsToUSD(value int64) float64 {
	return float64(value) / 100
}

func formatCost(value float64) string {
	return fmt.Sprintf("$%.2f", value)
}

// ratioPercent returns an unrounded percentage; the web layer decides how many
// digits to show.
func ratioPercent(value, total int64) float64 {
	if value <= 0 || total <= 0 {
		return 0
	}
	return float64(value) * 100 / float64(total)
}

func clampPercent(value float64) float64 {
	return math.Max(0, math.Min(100, value))
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func ageSeconds(now, fetched time.Time) int {
	if now.Before(fetched) {
		return 0
	}
	return int(now.Sub(fetched).Seconds())
}

func heatLevel(tokens, maxTokens int64) int {
	if tokens <= 0 || maxTokens <= 0 {
		return 0
	}
	ratio := float64(tokens) / float64(maxTokens)
	switch {
	case ratio <= 0.25:
		return 1
	case ratio <= 0.5:
		return 2
	case ratio <= 0.75:
		return 3
	default:
		return 4
	}
}
