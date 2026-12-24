package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/domain"
	"github.com/decade-app/decade/internal/security"
)

const (
	ZedProviderID      = "zed"
	zedUsersMeURL      = "https://cloud.zed.dev/client/users/me"
	zedBillingUsageURL = "https://cloud.zed.dev/frontend/billing/usage"
)

type Zed struct {
	client *http.Client
	creds  *CredentialStore
}

func NewZed(creds ...*CredentialStore) (*Zed, error) {
	client, err := security.NewAllowlistClient(8*time.Second, "cloud.zed.dev", "zed.dev")
	if err != nil {
		return nil, err
	}
	var store *CredentialStore
	if len(creds) > 0 {
		store = creds[0]
	}
	return &Zed{client: client, creds: store}, nil
}

func (z *Zed) ID() string { return ZedProviderID }

type zedUsageBlock struct {
	EditPredictions *zedUsageCount `json:"edit_predictions"`
	ModelRequests   *zedUsageCount `json:"model_requests"`
}

type zedSubscriptionPeriod struct {
	EndedAt string `json:"ended_at"`
	EndAt   string `json:"end_at"`
	End     string `json:"end"`
}

type zedMePlanObject struct {
	Plan               string                 `json:"plan"`
	Usage              *zedUsageBlock         `json:"usage"`
	SubscriptionPeriod *zedSubscriptionPeriod `json:"subscription_period"`
}

type zedMeResponse struct {
	User *struct {
		GitHubLogin string `json:"github_login"`
		Username    string `json:"username"`
	} `json:"user"`
	// Newer Zed builds may return `plan` either as a struct or a plain plan string.
	Plan               json.RawMessage        `json:"plan"`
	Usage              *zedUsageBlock         `json:"usage"`
	SubscriptionPeriod *zedSubscriptionPeriod `json:"subscription_period"`
}

func (m *zedMeResponse) parsedPlan() (planName string, usage *zedUsageBlock, period *zedSubscriptionPeriod) {
	if m == nil {
		return "", nil, nil
	}
	usage = m.Usage
	period = m.SubscriptionPeriod
	raw := strings.TrimSpace(string(m.Plan))
	if raw == "" || raw == "null" {
		return "", usage, period
	}
	if strings.HasPrefix(raw, `"`) {
		var s string
		if json.Unmarshal(m.Plan, &s) == nil {
			planName = strings.TrimSpace(s)
		}
		return planName, usage, period
	}
	var obj zedMePlanObject
	if json.Unmarshal(m.Plan, &obj) == nil {
		planName = strings.TrimSpace(obj.Plan)
		if obj.Usage != nil {
			usage = obj.Usage
		}
		if obj.SubscriptionPeriod != nil {
			period = obj.SubscriptionPeriod
		}
	}
	return planName, usage, period
}

type zedUsageCount struct {
	Used  float64 `json:"used"`
	Limit any     `json:"limit"`
}

type zedTokenSpend struct {
	SpendInCents float64 `json:"spend_in_cents"`
	LimitInCents float64 `json:"limit_in_cents"`
	UpdatedAt    string  `json:"updated_at"`
}

type zedBillingCurrentUsage struct {
	TokenSpend      *zedTokenSpend `json:"token_spend"`
	EditPredictions *zedUsageCount `json:"edit_predictions"`
	ModelRequests   *zedUsageCount `json:"model_requests"`
}

type zedBillingUsageResponse struct {
	Plan               string                  `json:"plan"`
	CurrentUsage       *zedBillingCurrentUsage `json:"current_usage"`
	TokenSpend         *zedTokenSpend          `json:"token_spend"`
	EditPredictions    *zedUsageCount          `json:"edit_predictions"`
	ModelRequests      *zedUsageCount          `json:"model_requests"`
	PeriodEnd          string                  `json:"billing_period_end"`
	BillingPeriod      *zedSubscriptionPeriod  `json:"billing_period"`
	SubscriptionPeriod *zedSubscriptionPeriod  `json:"subscription_period"`
}

func (b *zedBillingUsageResponse) resolvedUsage() (tokenSpend *zedTokenSpend, editPredictions *zedUsageCount, modelRequests *zedUsageCount, reset *time.Time) {
	if b == nil {
		return nil, nil, nil, nil
	}
	if b.CurrentUsage != nil {
		tokenSpend = b.CurrentUsage.TokenSpend
		editPredictions = b.CurrentUsage.EditPredictions
		modelRequests = b.CurrentUsage.ModelRequests
	}
	if tokenSpend == nil {
		tokenSpend = b.TokenSpend
	}
	if editPredictions == nil {
		editPredictions = b.EditPredictions
	}
	if modelRequests == nil {
		modelRequests = b.ModelRequests
	}
	reset = parseFlexibleTime(b.PeriodEnd)
	for _, p := range []*zedSubscriptionPeriod{b.BillingPeriod, b.SubscriptionPeriod} {
		if reset != nil || p == nil {
			continue
		}
		for _, raw := range []string{p.EndedAt, p.EndAt, p.End} {
			if ts := parseFlexibleTime(raw); ts != nil {
				reset = ts
				break
			}
		}
	}
	return tokenSpend, editPredictions, modelRequests, reset
}

func normalizeZedCookie(raw string) string {
	cookie := strings.TrimSpace(raw)
	if cookie == "" {
		return ""
	}
	if !strings.Contains(cookie, "=") {
		return "zed.session=" + cookie
	}
	return cookie
}

func (z *Zed) Fetch(ctx context.Context, now time.Time) (domain.QuotaCard, error) {
	card := domain.QuotaCard{
		Provider:    ZedProviderID,
		DisplayName: "Zed",
		Status:      domain.QuotaStatusNotConfigured,
		Beta:        true,
		Detail:      "Add a Zed session cookie or client token in Settings.",
		Quotas:      []domain.QuotaWindow{},
	}

	cred := z.creds.Get(ZedProviderID)
	cookie := normalizeZedCookie(cred.Cookie)
	if cookie == "" {
		cookie = normalizeZedCookie(cred.HeaderValue("Cookie"))
	}
	token := cred.Secret()
	source := "manual"
	if cookie == "" && token == "" && cred.HeaderValue("Authorization") == "" {
		return card, nil
	}

	var (
		gotAny     bool
		lastErr    error
		windows    []domain.QuotaWindow
		planName   string
		account    string
		detailText string
		resetTime  *time.Time
	)

	if cookie != "" {
		billing, err := z.fetchBillingUsage(ctx, cookie, cred.Headers)
		if err != nil {
			lastErr = err
		} else {
			gotAny = true
			if strings.TrimSpace(billing.Plan) != "" {
				planName = strings.TrimSpace(billing.Plan)
			}
			tokenSpend, editPreds, modelReqs, billingReset := billing.resolvedUsage()
			resetTime = billingReset
			if tokenSpend != nil && tokenSpend.LimitInCents > 0 {
				usedPct := clampPercent((tokenSpend.SpendInCents / tokenSpend.LimitInCents) * 100)
				windows = append(windows, domain.QuotaWindow{
					Key:              "token_spend",
					Label:            "Token Spend",
					UsedPercent:      usedPct,
					RemainingPercent: 100 - usedPct,
					ResetsAt:         resetTime,
				})
				detailText = fmt.Sprintf("$%.2f / $%.2f", tokenSpend.SpendInCents/100, tokenSpend.LimitInCents/100)
			} else if tokenSpend != nil {
				detailText = fmt.Sprintf("$%.2f spent", tokenSpend.SpendInCents/100)
			}
			if w, ok := zedCountWindow("edit_predictions", "Predictions", editPreds, resetTime); ok {
				windows = append(windows, w)
			}
			if w, ok := zedCountWindow("model_requests", "Models", modelReqs, resetTime); ok {
				windows = append(windows, w)
			}
		}
	}

	if token != "" || cred.HeaderValue("Authorization") != "" || cookie != "" {
		me, err := z.fetchMe(ctx, token, cookie, cred.Headers)
		if err != nil {
			if !gotAny {
				lastErr = err
			}
		} else {
			gotAny = true
			if me.User != nil {
				if login := strings.TrimSpace(me.User.GitHubLogin); login != "" {
					account = login
				} else if uname := strings.TrimSpace(me.User.Username); uname != "" {
					account = uname
				}
			}
			mePlan, meUsage, mePeriod := me.parsedPlan()
			if planName == "" && mePlan != "" {
				planName = mePlan
			}
			if resetTime == nil && mePeriod != nil {
				for _, raw := range []string{mePeriod.EndedAt, mePeriod.EndAt, mePeriod.End} {
					if ts := parseFlexibleTime(raw); ts != nil {
						resetTime = ts
						break
					}
				}
				// Backfill reset time on windows discovered from /frontend/billing/usage.
				if resetTime != nil {
					for i := range windows {
						if windows[i].ResetsAt == nil {
							windows[i].ResetsAt = resetTime
						}
					}
				}
			}
			if meUsage != nil {
				if !hasQuotaKey(windows, "edit_predictions") {
					if w, ok := zedCountWindow("edit_predictions", "Predictions", meUsage.EditPredictions, resetTime); ok {
						windows = append(windows, w)
					}
				}
				if !hasQuotaKey(windows, "model_requests") {
					if w, ok := zedCountWindow("model_requests", "Models", meUsage.ModelRequests, resetTime); ok {
						windows = append(windows, w)
					}
				}
			}
		}
	}

	if !gotAny {
		card.Status = domain.QuotaStatusError
		card.Source = source
		card.Detail = "Could not refresh Zed quota; verify session cookie or client token in Settings."
		return card, lastErr
	}
	fetchedAt := now.UTC()
	expiresAt := fetchedAt.Add(5 * time.Minute)
	card.Status = domain.QuotaStatusAvailable
	card.Source = "cloud.zed.dev"
	card.SourceState = PlanSourceStateConfirmed
	card.Plan = planName
	card.Account = account
	card.FetchedAt = &fetchedAt
	card.ExpiresAt = &expiresAt
	card.Quotas = windows
	card.Detail = detailText
	if card.Detail == "" && len(card.Quotas) == 0 {
		card.Detail = "Connected; add a zed.session cookie in Settings for token spend limits."
	}
	return card, nil
}

func (z *Zed) fetchBillingUsage(ctx context.Context, cookie string, customHeaders map[string]string) (*zedBillingUsageResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, zedBillingUsageURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Decade/0.1")
	req.Header.Set("Cookie", cookie)
	applyCustomHeaders(req, customHeaders)
	body, err := z.doRequest(req)
	if err != nil {
		return nil, err
	}
	var out zedBillingUsageResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (z *Zed) fetchMe(ctx context.Context, token, cookie string, customHeaders map[string]string) (*zedMeResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, zedUsersMeURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Decade/0.1")
	if token != "" {
		// Zed desktop uses `<user_id> <token>`; if the caller passed a raw token, use Bearer.
		if strings.Contains(token, " ") {
			req.Header.Set("Authorization", token)
		} else {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	applyCustomHeaders(req, customHeaders)
	body, err := z.doRequest(req)
	if err != nil {
		return nil, err
	}
	var out zedMeResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (z *Zed) doRequest(req *http.Request) ([]byte, error) {
	resp, err := z.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errors.New("Zed authentication expired")
	case http.StatusTooManyRequests:
		return nil, errors.New("Zed quota API is rate limited")
	default:
		return nil, fmt.Errorf("Zed API returned HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 128<<10))
}

func zedCountWindow(key, label string, count *zedUsageCount, reset *time.Time) (domain.QuotaWindow, bool) {
	if count == nil {
		return domain.QuotaWindow{}, false
	}
	limitVal, ok := parseAnyFloat(count.Limit)
	if !ok || limitVal <= 0 {
		return domain.QuotaWindow{}, false
	}
	usedPct := clampPercent((count.Used / limitVal) * 100)
	return domain.QuotaWindow{
		Key:              key,
		Label:            label,
		UsedPercent:      usedPct,
		RemainingPercent: 100 - usedPct,
		ResetsAt:         reset,
	}, true
}

func hasQuotaKey(windows []domain.QuotaWindow, key string) bool {
	for _, w := range windows {
		if w.Key == key {
			return true
		}
	}
	return false
}
