package providers

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

const ClaudeProviderID = "claude-code"

type Claude struct{}

func NewClaude() *Claude {
	return &Claude{}
}

func (c *Claude) ID() string {
	return ClaudeProviderID
}

type claudeStatusline struct {
	Plan       string                 `json:"plan"`
	Source     string                 `json:"source"`
	UpdatedAt  string                 `json:"updated_at"`
	Quotas     map[string]claudeQuota `json:"quotas"`
	RateLimits *struct {
		FiveHour *claudeOnwatchWindow `json:"five_hour"`
		SevenDay *claudeOnwatchWindow `json:"seven_day"`
	} `json:"rate_limits"`
	FiveHourUsedPercent      *float64 `json:"five_hour_used_percent"`
	FiveHourRemainingPercent *float64 `json:"five_hour_remaining_percent"`
	FiveHourResetsAt         string   `json:"five_hour_resets_at"`
	SevenDayUsedPercent      *float64 `json:"seven_day_used_percent"`
	SevenDayRemainingPercent *float64 `json:"seven_day_remaining_percent"`
	SevenDayResetsAt         string   `json:"seven_day_resets_at"`
}

type claudeQuota struct {
	Label            string   `json:"label"`
	UsedPercent      *float64 `json:"used_percent"`
	RemainingPercent *float64 `json:"remaining_percent"`
	ResetsAt         string   `json:"resets_at"`
}

type claudeOnwatchWindow struct {
	UsedPercentage      *float64 `json:"used_percentage"`
	RemainingPercentage *float64 `json:"remaining_percentage"`
	ResetsAt            int64    `json:"resets_at"`
}

func (c *Claude) Fetch(_ context.Context, now time.Time) (domain.QuotaCard, error) {
	card := domain.QuotaCard{
		Provider:    ClaudeProviderID,
		DisplayName: "Claude Code",
		Status:      domain.QuotaStatusNotConfigured,
		Detail:      "Claude statusline quota snapshot is not configured yet.",
		Quotas:      []domain.QuotaWindow{},
	}
	path := firstExistingFile(claudeStatuslineCandidates())
	if path == "" {
		return card, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		card.Detail = "Could not read the Claude quota snapshot."
		return card, err
	}
	var snapshot claudeStatusline
	if err := json.Unmarshal(data, &snapshot); err != nil {
		card.Detail = "Claude quota snapshot is not valid JSON."
		return card, err
	}
	quotas := claudeQuotaWindows(snapshot)
	if len(quotas) == 0 {
		card.Detail = "Claude quota snapshot contains no supported windows."
		return card, nil
	}

	fetchedAt := now.UTC()
	if info, err := os.Stat(path); err == nil {
		fetchedAt = info.ModTime().UTC()
	}
	expiresAt := fetchedAt.Add(5 * time.Minute)
	card.Status = domain.QuotaStatusAvailable
	card.Plan = snapshot.Plan
	card.Source = snapshot.Source
	if card.Source == "" {
		card.Source = "statusline"
	}
	card.FetchedAt = &fetchedAt
	card.ExpiresAt = &expiresAt
	card.Stale = now.After(expiresAt)
	card.Quotas = quotas
	card.Detail = ""
	if card.Stale {
		card.Detail = "Claude quota snapshot is stale; start or continue Claude Code to refresh it."
	}
	return card, nil
}

func claudeStatuslineCandidates() []string {
	var candidates []string
	if explicit := strings.TrimSpace(os.Getenv("DECADE_CLAUDE_STATUSLINE")); explicit != "" {
		candidates = append(candidates, explicit)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return candidates
	}
	return append(candidates,
		filepath.Join(home, ".claude", "statusline-snapshot.json"),
		filepath.Join(home, ".claude", "anthropic-statusline.json"),
		filepath.Join(home, ".onwatch", "data", "anthropic-statusline.json"),
	)
}

func claudeQuotaWindows(snapshot claudeStatusline) []domain.QuotaWindow {
	var quotas []domain.QuotaWindow
	add := func(key, label string, used, remaining *float64, rawReset string) {
		usedValue, remainingValue, ok := quotaPercents(used, remaining)
		if !ok {
			return
		}
		var resetsAt *time.Time
		if strings.TrimSpace(rawReset) != "" {
			parsed, err := time.Parse(time.RFC3339, rawReset)
			if err != nil {
				return
			}
			parsed = parsed.UTC()
			resetsAt = &parsed
		}
		quotas = append(quotas, domain.QuotaWindow{
			Key:              key,
			Label:            label,
			UsedPercent:      usedValue,
			RemainingPercent: remainingValue,
			ResetsAt:         resetsAt,
		})
	}

	if len(snapshot.Quotas) > 0 {
		keys := make([]string, 0, len(snapshot.Quotas))
		for key := range snapshot.Quotas {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			quota := snapshot.Quotas[key]
			label := quota.Label
			if label == "" {
				label = key
			}
			add(key, label, quota.UsedPercent, quota.RemainingPercent, quota.ResetsAt)
		}
	} else if snapshot.RateLimits != nil {
		if window := snapshot.RateLimits.FiveHour; window != nil {
			add("five_hour", "5 hours", window.UsedPercentage, window.RemainingPercentage, unixReset(window.ResetsAt))
		}
		if window := snapshot.RateLimits.SevenDay; window != nil {
			add("seven_day", "7 days", window.UsedPercentage, window.RemainingPercentage, unixReset(window.ResetsAt))
		}
	} else {
		add("five_hour", "5 hours", snapshot.FiveHourUsedPercent, snapshot.FiveHourRemainingPercent, snapshot.FiveHourResetsAt)
		add("seven_day", "7 days", snapshot.SevenDayUsedPercent, snapshot.SevenDayRemainingPercent, snapshot.SevenDayResetsAt)
	}
	return quotas
}

func quotaPercents(used, remaining *float64) (float64, float64, bool) {
	switch {
	case used != nil && remaining != nil:
		if !validPercent(*used) || !validPercent(*remaining) {
			return 0, 0, false
		}
		return *used, *remaining, true
	case used != nil:
		if !validPercent(*used) {
			return 0, 0, false
		}
		return *used, 100 - *used, true
	case remaining != nil:
		if !validPercent(*remaining) {
			return 0, 0, false
		}
		return 100 - *remaining, *remaining, true
	default:
		return 0, 0, false
	}
}

func validPercent(value float64) bool {
	return value >= 0 && value <= 100
}

func unixReset(value int64) string {
	if value <= 0 {
		return ""
	}
	return time.Unix(value, 0).UTC().Format(time.RFC3339)
}

func firstExistingFile(paths []string) string {
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}
