package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/domain"
	"github.com/decade-app/decade/internal/security"
)

const (
	OpenRouterProviderID = "openrouter"
	openRouterCreditsURL = "https://openrouter.ai/api/v1/credits"
	openRouterKeyURL     = "https://openrouter.ai/api/v1/key"
)

var (
	errOpenRouterUnauthorized = errors.New("OpenRouter key rejected")
	errOpenRouterForbidden    = errors.New("OpenRouter key lacks credits scope")
)

type OpenRouter struct {
	client *http.Client
	creds  *CredentialStore
}

func NewOpenRouter(creds ...*CredentialStore) (*OpenRouter, error) {
	client, err := security.NewAllowlistClient(8*time.Second, "openrouter.ai")
	if err != nil {
		return nil, err
	}
	var store *CredentialStore
	if len(creds) > 0 {
		store = creds[0]
	}
	return &OpenRouter{client: client, creds: store}, nil
}

func (o *OpenRouter) ID() string { return OpenRouterProviderID }

type openRouterCreditsResponse struct {
	Data struct {
		TotalCredits float64 `json:"total_credits"`
		TotalUsage   float64 `json:"total_usage"`
	} `json:"data"`
}

type openRouterKeyResponse struct {
	Data struct {
		Label           string   `json:"label"`
		Usage           float64  `json:"usage"`
		UsageDaily      float64  `json:"usage_daily"`
		UsageWeekly     float64  `json:"usage_weekly"`
		UsageMonthly    float64  `json:"usage_monthly"`
		Limit           *float64 `json:"limit"`
		LimitRemaining  *float64 `json:"limit_remaining"`
		LimitReset      string   `json:"limit_reset"`
		IsFreeTier      bool     `json:"is_free_tier"`
		IsManagementKey bool     `json:"is_management_key"`
	} `json:"data"`
}

func (o *OpenRouter) Fetch(ctx context.Context, now time.Time) (domain.QuotaCard, error) {
	card := domain.QuotaCard{
		Provider:    OpenRouterProviderID,
		DisplayName: "OpenRouter",
		Status:      domain.QuotaStatusNotConfigured,
		Detail:      "Add an OpenRouter API key or management key in Settings.",
		Quotas:      []domain.QuotaWindow{},
	}
	cred := o.creds.Get(OpenRouterProviderID)
	key := cred.Secret()
	source := "manual"
	if key == "" {
		for _, envName := range []string{"OPENROUTER_API_KEY", "OPENROUTER_MANAGEMENT_KEY", "OPENROUTER_PROVISIONING_KEY"} {
			if env := strings.TrimSpace(os.Getenv(envName)); env != "" {
				key = env
				source = "env"
				break
			}
		}
	}
	if key == "" && cred.HeaderValue("Authorization") == "" {
		return card, nil
	}

	fetchedAt := now.UTC()
	expiresAt := fetchedAt.Add(5 * time.Minute)

	// Management/owner keys succeed on /credits; standard API keys get 403 and fall back to /key.
	credits, creditsErr := o.fetchCredits(ctx, key, cred.Headers)
	if creditsErr == nil && credits.Data.TotalCredits > 0 {
		usedPct := clampPercent((credits.Data.TotalUsage / credits.Data.TotalCredits) * 100)
		card.Status = domain.QuotaStatusAvailable
		card.Source = "openrouter.ai/api/v1/credits"
		card.SourceState = PlanSourceStateConfirmed
		card.FetchedAt = &fetchedAt
		card.ExpiresAt = &expiresAt
		card.Quotas = []domain.QuotaWindow{{
			Key:              "credits",
			Label:            "Credits",
			UsedPercent:      usedPct,
			RemainingPercent: 100 - usedPct,
		}}
		card.Detail = fmt.Sprintf("$%.2f / $%.2f used", credits.Data.TotalUsage, credits.Data.TotalCredits)
		return card, nil
	}
	if errors.Is(creditsErr, errOpenRouterUnauthorized) {
		card.Status = domain.QuotaStatusError
		card.Source = source
		card.Detail = sanitizeOpenRouterErr(creditsErr)
		return card, creditsErr
	}

	keyInfo, keyErr := o.fetchKey(ctx, key, cred.Headers)
	if keyErr == nil {
		card.Status = domain.QuotaStatusAvailable
		card.Source = "openrouter.ai/api/v1/key"
		card.SourceState = PlanSourceStateConfirmed
		card.FetchedAt = &fetchedAt
		card.ExpiresAt = &expiresAt
		if keyInfo.Data.IsFreeTier {
			card.Plan = "free"
		}
		if keyInfo.Data.Limit != nil && *keyInfo.Data.Limit > 0 {
			limit := *keyInfo.Data.Limit
			used := openRouterPeriodUsed(keyInfo)
			if keyInfo.Data.LimitRemaining != nil {
				used = max(0, limit-*keyInfo.Data.LimitRemaining)
			}
			usedPct := clampPercent((used / limit) * 100)
			card.Quotas = []domain.QuotaWindow{{
				Key:              "key_limit",
				Label:            openRouterLimitLabel(keyInfo.Data.LimitReset),
				UsedPercent:      usedPct,
				RemainingPercent: 100 - usedPct,
				ResetsAt:         openRouterNextReset(keyInfo.Data.LimitReset, now),
			}}
			card.Detail = fmt.Sprintf("$%.2f / $%.2f used", used, limit)
		} else {
			card.Detail = fmt.Sprintf("$%.2f used (no key limit set)", keyInfo.Data.Usage)
		}
		return card, nil
	}

	card.Source = source
	if creditsErr == nil {
		card.Status = domain.QuotaStatusAvailable
		card.Source = "openrouter.ai/api/v1/credits"
		card.SourceState = PlanSourceStateConfirmed
		card.FetchedAt = &fetchedAt
		card.ExpiresAt = &expiresAt
		card.Detail = fmt.Sprintf("$%.2f used (no credits purchased)", credits.Data.TotalUsage)
		return card, nil
	}
	card.Status = domain.QuotaStatusError
	card.Detail = sanitizeOpenRouterErr(keyErr)
	return card, keyErr
}

func openRouterPeriodUsed(info *openRouterKeyResponse) float64 {
	if info == nil {
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(info.Data.LimitReset)) {
	case "daily":
		if info.Data.UsageDaily > 0 {
			return info.Data.UsageDaily
		}
	case "weekly":
		if info.Data.UsageWeekly > 0 {
			return info.Data.UsageWeekly
		}
	case "monthly":
		if info.Data.UsageMonthly > 0 {
			return info.Data.UsageMonthly
		}
	}
	return info.Data.Usage
}

func openRouterLimitLabel(limitReset string) string {
	switch strings.ToLower(strings.TrimSpace(limitReset)) {
	case "daily":
		return "Daily"
	case "weekly":
		return "Weekly"
	case "monthly":
		return "Monthly"
	default:
		return "Key"
	}
}

func openRouterNextReset(limitReset string, now time.Time) *time.Time {
	utc := now.UTC()
	switch strings.ToLower(strings.TrimSpace(limitReset)) {
	case "daily":
		next := time.Date(utc.Year(), utc.Month(), utc.Day()+1, 0, 0, 0, 0, time.UTC)
		return &next
	case "weekly":
		// OpenRouter weekly key limits reset Monday 00:00 UTC.
		daysUntilMonday := (8 - int(utc.Weekday())) % 7
		if daysUntilMonday == 0 {
			daysUntilMonday = 7
		}
		next := time.Date(utc.Year(), utc.Month(), utc.Day()+daysUntilMonday, 0, 0, 0, 0, time.UTC)
		return &next
	case "monthly":
		next := time.Date(utc.Year(), utc.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		return &next
	default:
		return nil
	}
}

func (o *OpenRouter) fetchCredits(ctx context.Context, key string, customHeaders map[string]string) (*openRouterCreditsResponse, error) {
	body, err := o.doGET(ctx, openRouterCreditsURL, key, customHeaders)
	if err != nil {
		return nil, err
	}
	var out openRouterCreditsResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (o *OpenRouter) fetchKey(ctx context.Context, key string, customHeaders map[string]string) (*openRouterKeyResponse, error) {
	body, err := o.doGET(ctx, openRouterKeyURL, key, customHeaders)
	if err != nil {
		return nil, err
	}
	var out openRouterKeyResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (o *OpenRouter) doGET(ctx context.Context, endpoint, key string, customHeaders map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Decade/0.1")
	if strings.TrimSpace(key) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(key))
	}
	applyCustomHeaders(req, customHeaders)
	resp, err := o.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, errOpenRouterUnauthorized
	case http.StatusForbidden:
		return nil, errOpenRouterForbidden
	case http.StatusTooManyRequests:
		return nil, errors.New("OpenRouter API rate limited")
	default:
		return nil, fmt.Errorf("OpenRouter API returned HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<10))
}

func sanitizeOpenRouterErr(err error) string {
	if err == nil {
		return ""
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "rejected") || strings.Contains(lower, "scope") {
		return "OpenRouter key rejected; check the key in Settings."
	}
	if strings.Contains(lower, "rate limit") {
		return "OpenRouter API is rate limited."
	}
	return "Could not refresh OpenRouter credits."
}
