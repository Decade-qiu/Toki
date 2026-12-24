package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/domain"
	"github.com/decade-app/decade/internal/security"
)

const (
	ClaudeProviderID       = "claude-code"
	claudeOAuthUsageURL    = "https://api.anthropic.com/api/oauth/usage"
	claudeOAuthBetaHeader  = "oauth-2025-04-20"
	claudeDefaultUserAgent = "claude-code/2.1.74"
)

type Claude struct {
	client *http.Client
	creds  *CredentialStore
}

func NewClaude(creds ...*CredentialStore) *Claude {
	var store *CredentialStore
	if len(creds) > 0 {
		store = creds[0]
	}
	client, _ := security.NewAllowlistClient(8*time.Second, "api.anthropic.com")
	return &Claude{client: client, creds: store}
}

func (c *Claude) ID() string {
	return ClaudeProviderID
}

type claudeOAuthFile struct {
	ClaudeAIOAuth *struct {
		AccessToken      string `json:"accessToken"`
		SubscriptionType string `json:"subscriptionType"`
		RateLimitTier    string `json:"rateLimitTier"`
		ExpiresAt        int64  `json:"expiresAt"`
	} `json:"claudeAiOauth"`
	AccessToken      string `json:"accessToken"`
	SubscriptionType string `json:"subscriptionType"`
	RateLimitTier    string `json:"rateLimitTier"`
}

type claudeOAuthWindow struct {
	Utilization *float64 `json:"utilization"`
	ResetsAt    string   `json:"resets_at"`
}

type claudeOAuthUsageResponse struct {
	FiveHour       *claudeOAuthWindow `json:"five_hour"`
	SevenDay       *claudeOAuthWindow `json:"seven_day"`
	SevenDayOpus   *claudeOAuthWindow `json:"seven_day_opus"`
	SevenDaySonnet *claudeOAuthWindow `json:"seven_day_sonnet"`
	ExtraUsage     *struct {
		IsEnabled    bool     `json:"is_enabled"`
		Utilization  *float64 `json:"utilization"`
		MonthlyLimit *float64 `json:"monthly_limit"`
		UsedCredits  *float64 `json:"used_credits"`
	} `json:"extra_usage"`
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

func (c *Claude) Fetch(ctx context.Context, now time.Time) (domain.QuotaCard, error) {
	card := domain.QuotaCard{
		Provider:    ClaudeProviderID,
		DisplayName: "Claude Code",
		Status:      domain.QuotaStatusNotConfigured,
		Detail:      "Add an OAuth token in Settings, provide ~/.claude/.credentials.json, or configure a statusline snapshot.",
		Quotas:      []domain.QuotaWindow{},
	}

	cred := c.creds.Get(ClaudeProviderID)
	token, plan, source := resolveClaudeOAuthToken(cred)
	hasCustomAuth := cred.HeaderValue("Authorization") != ""
	var oauthErr error
	if (token != "" || hasCustomAuth) && c.client != nil {
		resp, err := c.fetchOAuth(ctx, token, cred.Headers)
		if err == nil {
			quotas := claudeOAuthQuotaWindows(resp)
			if len(quotas) > 0 {
				fetchedAt := now.UTC()
				expiresAt := fetchedAt.Add(5 * time.Minute)
				card.Status = domain.QuotaStatusAvailable
				card.Plan = plan
				card.Source = source
				card.SourceState = PlanSourceStateConfirmed
				card.FetchedAt = &fetchedAt
				card.ExpiresAt = &expiresAt
				card.Quotas = quotas
				card.Detail = ""
				return card, nil
			}
		} else {
			oauthErr = err
		}
	}

	// Fallback to local statusline snapshot (zero outbound network requests).
	statusCard, statusErr, found := fetchClaudeStatusline(now)
	if found && statusErr == nil && statusCard.Status == domain.QuotaStatusAvailable {
		return statusCard, nil
	}
	if oauthErr != nil {
		card.Status = domain.QuotaStatusError
		card.Source = source
		card.Detail = sanitizeClaudeErr(oauthErr)
		return card, oauthErr
	}
	if found {
		return statusCard, statusErr
	}
	return card, nil
}

func resolveClaudeOAuthToken(cred ProviderCredential) (token, plan, source string) {
	if manual := cred.Secret(); manual != "" {
		return manual, "", "manual"
	}
	for _, path := range claudeCredentialsCandidates() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if tok, sub := parseClaudeOAuthPayload(data); tok != "" {
			return tok, sub, "credentials-file"
		}
	}
	return "", "", ""
}

func claudeCredentialsCandidates() []string {
	var out []string
	if explicit := strings.TrimSpace(os.Getenv("DECADE_CLAUDE_CREDENTIALS")); explicit != "" {
		out = append(out, explicit)
	}
	if cfgDir := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); cfgDir != "" {
		out = append(out, filepath.Join(cfgDir, ".credentials.json"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		out = append(out, filepath.Join(home, ".claude", ".credentials.json"))
	}
	return out
}

func parseClaudeOAuthPayload(data []byte) (token, plan string) {
	var parsed claudeOAuthFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", ""
	}
	if parsed.ClaudeAIOAuth != nil && strings.TrimSpace(parsed.ClaudeAIOAuth.AccessToken) != "" {
		return strings.TrimSpace(parsed.ClaudeAIOAuth.AccessToken), formatClaudePlan(parsed.ClaudeAIOAuth.SubscriptionType, parsed.ClaudeAIOAuth.RateLimitTier)
	}
	if strings.TrimSpace(parsed.AccessToken) != "" {
		return strings.TrimSpace(parsed.AccessToken), formatClaudePlan(parsed.SubscriptionType, parsed.RateLimitTier)
	}
	return "", ""
}

func formatClaudePlan(subscriptionType, rateLimitTier string) string {
	sub := strings.TrimSpace(subscriptionType)
	tier := strings.ToLower(strings.TrimSpace(rateLimitTier))
	if strings.Contains(tier, "max_20x") {
		return "max 20x"
	}
	if strings.Contains(tier, "max_5x") {
		return "max 5x"
	}
	if sub != "" {
		return sub
	}
	switch {
	case strings.Contains(tier, "max"):
		return "max"
	case strings.Contains(tier, "pro"):
		return "pro"
	case strings.Contains(tier, "team"):
		return "team"
	case strings.Contains(tier, "enterprise"):
		return "enterprise"
	default:
		return ""
	}
}

func (c *Claude) fetchOAuth(ctx context.Context, token string, customHeaders map[string]string) (*claudeOAuthUsageResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, claudeOAuthUsageURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("anthropic-beta", claudeOAuthBetaHeader)
	req.Header.Set("User-Agent", claudeDefaultUserAgent)
	if strings.TrimSpace(token) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	}
	applyCustomHeaders(req, customHeaders)
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errors.New("Claude authentication expired; run `claude` login again")
	case http.StatusTooManyRequests:
		return nil, errors.New("Claude quota API is rate limited")
	default:
		return nil, fmt.Errorf("Claude quota API returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, err
	}
	var output claudeOAuthUsageResponse
	if err := json.Unmarshal(body, &output); err != nil {
		return nil, fmt.Errorf("decode Claude quota response: %w", err)
	}
	return &output, nil
}

func claudeOAuthQuotaWindows(resp *claudeOAuthUsageResponse) []domain.QuotaWindow {
	if resp == nil {
		return nil
	}
	var quotas []domain.QuotaWindow
	add := func(key, label string, w *claudeOAuthWindow) {
		if w == nil || w.Utilization == nil {
			return
		}
		used := clampPercent(*w.Utilization)
		quotas = append(quotas, domain.QuotaWindow{
			Key:              key,
			Label:            label,
			UsedPercent:      used,
			RemainingPercent: 100 - used,
			ResetsAt:         parseFlexibleTime(w.ResetsAt),
		})
	}
	add("five_hour", "5 hours", resp.FiveHour)
	add("seven_day", "7 days", resp.SevenDay)
	add("seven_day_opus", "Opus 7d", resp.SevenDayOpus)
	add("seven_day_sonnet", "Sonnet 7d", resp.SevenDaySonnet)
	if resp.ExtraUsage != nil && resp.ExtraUsage.IsEnabled {
		var used float64
		hasUsed := false
		if resp.ExtraUsage.Utilization != nil {
			used = clampPercent(*resp.ExtraUsage.Utilization)
			hasUsed = true
		} else if resp.ExtraUsage.MonthlyLimit != nil && *resp.ExtraUsage.MonthlyLimit > 0 && resp.ExtraUsage.UsedCredits != nil {
			used = clampPercent((*resp.ExtraUsage.UsedCredits / *resp.ExtraUsage.MonthlyLimit) * 100)
			hasUsed = true
		}
		if hasUsed {
			quotas = append(quotas, domain.QuotaWindow{
				Key:              "extra_usage",
				Label:            "Extra",
				UsedPercent:      used,
				RemainingPercent: 100 - used,
			})
		}
	}
	return quotas
}

func sanitizeClaudeErr(err error) string {
	if err == nil {
		return ""
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "rate limit") {
		return "Claude quota API is rate limited; try again later."
	}
	if strings.Contains(lower, "auth") || strings.Contains(lower, "expired") {
		return "Claude OAuth expired; sign in again or update credentials in Settings."
	}
	return "Could not refresh Claude quota from OAuth API."
}

func fetchClaudeStatusline(now time.Time) (domain.QuotaCard, error, bool) {
	card := domain.QuotaCard{
		Provider:    ClaudeProviderID,
		DisplayName: "Claude Code",
		Status:      domain.QuotaStatusNotConfigured,
		Detail:      "Claude statusline quota snapshot is not configured yet.",
		Quotas:      []domain.QuotaWindow{},
	}
	path := firstExistingFile(claudeStatuslineCandidates())
	if path == "" {
		return card, nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		card.Detail = "Could not read the Claude quota snapshot."
		return card, err, true
	}
	var snapshot claudeStatusline
	if err := json.Unmarshal(data, &snapshot); err != nil {
		card.Detail = "Claude quota snapshot is not valid JSON."
		return card, err, true
	}
	quotas := claudeQuotaWindows(snapshot)
	if len(quotas) == 0 {
		card.Detail = "Claude quota snapshot contains no supported windows."
		return card, nil, true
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
	return card, nil, true
}

func claudeStatuslineCandidates() []string {
	var candidates []string
	if explicit := strings.TrimSpace(os.Getenv("DECADE_CLAUDE_STATUSLINE")); explicit != "" {
		candidates = append(candidates, explicit)
	}
	if cfgDir := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); cfgDir != "" {
		candidates = append(candidates,
			filepath.Join(cfgDir, "statusline-snapshot.json"),
			filepath.Join(cfgDir, "anthropic-statusline.json"),
		)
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
			resetsAt = parseFlexibleTime(rawReset)
			if resetsAt == nil {
				return
			}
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
