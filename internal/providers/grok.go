package providers

// plan_grok.go detects Grok Build (xAI `grok` CLI) subscription credentials and
// fetches the user's monthly credit usage from cli-chat-proxy.grok.com.
//
// Privacy guardrails:
//   - We only read $GROK_HOME/auth.json or ~/.grok/auth.json. We never read
//     browser cookies or Keychain.
//   - The OAuth/session bearer is sent in-process to cli-chat-proxy.grok.com
//     only. The endpoint host is hard-coded; there is no env knob to redirect
//     it elsewhere, so a malicious env cannot exfiltrate the bearer.
//   - The bearer is never uploaded to a Decade backend or written to logs.
//   - When only an XAI_API_KEY is present (and no session token in auth.json),
//     the provider reports unsupported_api_key — we do not introspect API-key
//     billing on console.x.ai.
//   - Credential presence in auth.json is treated as the user consent signal
//     for live quota refresh (same model as Codex OAuth / Cursor login).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/security"
)

// grokAuthEntry is one account blob under ~/.grok/auth.json. The file is a map
// keyed by "https://auth.x.ai::<principal-id>" (or similar issuer::id forms).
type grokAuthEntry struct {
	Key        string `json:"key"`
	AuthMode   string `json:"auth_mode"`
	UserID     string `json:"user_id"`
	Email      string `json:"email"`
	ExpiresAt  string `json:"expires_at"`
	CreateTime string `json:"create_time"`
}

// grokMoneyVal wraps the `{ "val": <number> }` money/credit counters returned
// by the Grok Build billing endpoint. Units are opaque credit points (the
// menubar only needs ratios).
type grokMoneyVal struct {
	Val float64 `json:"val"`
}

// grokPeriod captures nested `{ "end": "..." }` billing cycle shapes.
type grokPeriod struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// grokBillingConfig is the live monthly credit window.
type grokBillingConfig struct {
	MonthlyLimit       *grokMoneyVal `json:"monthlyLimit"`
	Used               *grokMoneyVal `json:"used"`
	OnDemandCap        *grokMoneyVal `json:"onDemandCap"`
	OnDemandUsed       *grokMoneyVal `json:"onDemandUsed"`
	PrepaidBalance     *grokMoneyVal `json:"prepaidBalance"`
	CreditUsagePercent *float64      `json:"creditUsagePercent"`
	BillingPeriodStart string        `json:"billingPeriodStart"`
	BillingPeriodEnd   string        `json:"billingPeriodEnd"`
	CurrentPeriod      *grokPeriod   `json:"currentPeriod"`
}

// grokBillingResponse is the GET /v1/billing body.
type grokBillingResponse struct {
	Config             *grokBillingConfig `json:"config"`
	CreditUsagePercent *float64           `json:"creditUsagePercent"`
	BillingPeriodEnd   string             `json:"billingPeriodEnd"`
	CurrentPeriod      *grokPeriod        `json:"currentPeriod"`
}

// grokSettingsResponse is a minimal slice of GET /v1/settings used only for
// the human-readable subscription tier label.
type grokSettingsResponse struct {
	SubscriptionTierDisplay string `json:"subscription_tier_display"`
}

// grokUsageBundle is the combined live-fetch result: billing is required for
// quotas; settings is best-effort for the plan label.
type grokUsageBundle struct {
	Billing  *grokBillingResponse
	Settings *grokSettingsResponse
}

func grokAuthCandidates() []string {
	if v := strings.TrimSpace(os.Getenv("GROK_HOME")); v != "" {
		return []string{filepath.Join(v, "auth.json")}
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		return nil
	}
	return []string{filepath.Join(home, ".grok", "auth.json")}
}

// resolveGrokSessionToken returns a Grok Build session bearer from
// auth.json, plus a redacted account hint for the card. API-key-only accounts
// are reported separately so the card can surface unsupported_api_key.
func resolveGrokSessionToken() (token, account string, apiKeyOnly bool, err error) {
	path := firstExistingFile(grokAuthCandidates())
	if path == "" {
		if strings.TrimSpace(os.Getenv("XAI_API_KEY")) != "" || strings.TrimSpace(os.Getenv("GROK_CODE_XAI_API_KEY")) != "" {
			return "", "", true, nil
		}
		return "", "", false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", false, fmt.Errorf("grok auth: %w", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return "", "", false, fmt.Errorf("grok auth parse: %w", err)
	}
	var best grokAuthEntry
	var bestExpiry time.Time
	found := false
	for _, blob := range raw {
		var entry grokAuthEntry
		if err := json.Unmarshal(blob, &entry); err != nil {
			continue
		}
		if strings.TrimSpace(entry.Key) == "" {
			continue
		}
		exp := parseGrokAuthTime(entry.ExpiresAt)
		if !found || exp.After(bestExpiry) {
			best = entry
			bestExpiry = exp
			found = true
		}
	}
	if !found {
		if strings.TrimSpace(os.Getenv("XAI_API_KEY")) != "" || strings.TrimSpace(os.Getenv("GROK_CODE_XAI_API_KEY")) != "" {
			return "", "", true, nil
		}
		return "", "", false, nil
	}
	account = strings.TrimSpace(best.UserID)
	if account == "" {
		account = redactAccountForDisplay(best.Email)
	}
	return strings.TrimSpace(best.Key), account, false, nil
}

func parseGrokAuthTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// LoadGrokPlan returns the Grok Build subscription card. fetcher is injected
// so tests do not reach the upstream endpoint; production callers pass nil to
// use the real HTTP client. liveFetch mirrors Codex/Cursor: when false, a
// "subscription detected" card is returned without a network round-trip.
func LoadGrokPlan(now time.Time, liveFetch bool, fetcher func(ctx context.Context, accessToken string) (*grokUsageBundle, error)) PlanProviderResult {
	return LoadGrokPlanWithCred(now, liveFetch, ProviderCredential{}, fetcher)
}

func LoadGrokPlanWithCred(now time.Time, liveFetch bool, cred ProviderCredential, fetcher func(ctx context.Context, accessToken string) (*grokUsageBundle, error)) PlanProviderResult {
	return LoadGrokPlanWithContext(context.Background(), now, liveFetch, cred, fetcher)
}

func LoadGrokPlanWithContext(parentCtx context.Context, now time.Time, liveFetch bool, cred ProviderCredential, fetcher func(ctx context.Context, accessToken string) (*grokUsageBundle, error)) PlanProviderResult {
	return loadGrokPlanWithClient(parentCtx, now, liveFetch, cred, nil, fetcher)
}

func loadGrokPlanWithClient(parentCtx context.Context, now time.Time, liveFetch bool, cred ProviderCredential, client *http.Client, fetcher func(ctx context.Context, accessToken string) (*grokUsageBundle, error)) PlanProviderResult {
	card := MenubarPlanCard{
		Provider:    PlanProviderGrok,
		DisplayName: "Grok",
		Status:      PlanStatusNotConfigured,
		Detail:      "Sign in via `grok login` to track your subscription quota.",
	}

	var (
		token      string
		account    string
		apiKeyOnly bool
		err        error
	)
	if manual := cred.Secret(); manual != "" {
		token = manual
		card.Source = "manual"
	} else {
		token, account, apiKeyOnly, err = resolveGrokSessionToken()
	}
	hasCustomAuth := cred.HeaderValue("Authorization") != ""
	if err != nil {
		card.Status = PlanStatusError
		card.Detail = "could not read Grok auth.json"
		return PlanProviderResult{Card: card, Err: err}
	}
	if apiKeyOnly && !hasCustomAuth {
		card.Status = PlanStatusUnsupportedKey
		card.Detail = "This Grok account is using an API key, so subscription quota is not available."
		card.UnsupportedReason = "api_key"
		return PlanProviderResult{Card: card}
	}
	if token == "" && !hasCustomAuth {
		return PlanProviderResult{Card: card}
	}

	card.Account = account
	if card.Source == "" {
		card.Source = "auth.json"
	}

	if !liveFetch {
		card.Status = PlanStatusSupported
		card.Detail = "Subscription detected, but live quota refresh is unavailable in this run."
		return PlanProviderResult{Card: card}
	}

	if fetcher == nil {
		fetcher = func(ctx context.Context, accessToken string) (*grokUsageBundle, error) {
			return fetchGrokUsageHTTPWithClient(ctx, client, accessToken, cred.Headers)
		}
	}

	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(parentCtx, 8*time.Second)
	defer cancel()

	bundle, err := fetcher(ctx, token)
	if err != nil {
		card.Status = PlanStatusError
		card.Detail = sanitizeGrokErrMessage(err)
		return PlanProviderResult{Card: card, Err: fmt.Errorf("grok usage: %w", err)}
	}
	if bundle == nil || bundle.Billing == nil || (bundle.Billing.Config == nil && bundle.Billing.CreditUsagePercent == nil) {
		card.Status = PlanStatusError
		card.Detail = "No billing data available."
		return PlanProviderResult{Card: card, Err: errors.New("grok billing: empty response")}
	}

	card.Status = PlanStatusSupported
	card.Source = "cli-chat-proxy.grok.com/v1/billing"
	if bundle.Settings != nil {
		card.Plan = strings.TrimSpace(bundle.Settings.SubscriptionTierDisplay)
	}
	card.Quotas = grokQuotasFromResponse(bundle.Billing, now)
	card.Detail = ""
	if len(card.Quotas) == 0 {
		card.Detail = "Subscription detected, but no monthly credit limit was reported."
	}
	card = stampPlanCard(card, card.Source, PlanSourceStateConfirmed, now, now)
	return PlanProviderResult{Card: card}
}

func grokQuotasFromResponse(resp *grokBillingResponse, now time.Time) []MenubarPlanQuota {
	if resp == nil {
		return nil
	}
	periodEnd := strings.TrimSpace(resp.BillingPeriodEnd)
	if periodEnd == "" && resp.CurrentPeriod != nil {
		periodEnd = strings.TrimSpace(resp.CurrentPeriod.End)
	}
	if resp.Config != nil {
		if strings.TrimSpace(resp.Config.BillingPeriodEnd) != "" {
			periodEnd = strings.TrimSpace(resp.Config.BillingPeriodEnd)
		} else if resp.Config.CurrentPeriod != nil && strings.TrimSpace(resp.Config.CurrentPeriod.End) != "" {
			periodEnd = strings.TrimSpace(resp.Config.CurrentPeriod.End)
		}
	}

	out := make([]MenubarPlanQuota, 0, 2)
	if resp.Config != nil {
		if q, ok := grokQuotaFromAmounts(PlanQuotaGrokMonthly, "mo", resp.Config.Used, resp.Config.MonthlyLimit, periodEnd, now); ok {
			out = append(out, q)
		}
	}
	if len(out) == 0 {
		var pct *float64
		if resp.Config != nil && resp.Config.CreditUsagePercent != nil {
			pct = resp.Config.CreditUsagePercent
		} else if resp.CreditUsagePercent != nil {
			pct = resp.CreditUsagePercent
		}
		if pct != nil {
			q := MenubarPlanQuota{
				Key:              PlanQuotaGrokMonthly,
				Label:            "mo",
				UsedPercent:      *pct,
				RemainingPercent: 100 - *pct,
			}
			if ts := parseGrokAuthTime(periodEnd); !ts.IsZero() {
				q.ResetsAt = ts.UTC().Format(time.RFC3339)
				if now.After(ts.Add(time.Minute)) {
					q.Stale = true
				}
			}
			out = append(out, safeNormalizeQuota(q))
		}
	}
	if resp.Config != nil {
		if q, ok := grokQuotaFromAmounts(PlanQuotaGrokOnDemand, "OD", resp.Config.OnDemandUsed, resp.Config.OnDemandCap, periodEnd, now); ok {
			out = append(out, q)
		}
	}
	return out
}

func grokQuotasFromBilling(cfg *grokBillingConfig, now time.Time) []MenubarPlanQuota {
	if cfg == nil {
		return nil
	}
	out := make([]MenubarPlanQuota, 0, 2)
	if q, ok := grokQuotaFromAmounts(PlanQuotaGrokMonthly, "mo", cfg.Used, cfg.MonthlyLimit, cfg.BillingPeriodEnd, now); ok {
		out = append(out, q)
	}
	if q, ok := grokQuotaFromAmounts(PlanQuotaGrokOnDemand, "OD", cfg.OnDemandUsed, cfg.OnDemandCap, cfg.BillingPeriodEnd, now); ok {
		out = append(out, q)
	}
	return out
}

func grokQuotaFromAmounts(key, label string, used, limit *grokMoneyVal, resetsAt string, now time.Time) (MenubarPlanQuota, bool) {
	if limit == nil || limit.Val <= 0 {
		return MenubarPlanQuota{}, false
	}
	usedVal := 0.0
	if used != nil {
		usedVal = used.Val
	}
	pct := (usedVal / limit.Val) * 100
	q := MenubarPlanQuota{
		Key:              key,
		Label:            label,
		UsedPercent:      pct,
		RemainingPercent: 100 - pct,
	}
	if ts := parseGrokAuthTime(resetsAt); !ts.IsZero() {
		q.ResetsAt = ts.UTC().Format(time.RFC3339)
		if now.After(ts.Add(time.Minute)) {
			q.Stale = true
		}
	}
	return safeNormalizeQuota(q), true
}

// grokBillingURL is hard-pinned so the session bearer never leaves xAI's
// Grok Build chat proxy. Do not add an env override.
const grokBillingURL = "https://cli-chat-proxy.grok.com/v1/billing"
const grokSettingsURL = "https://cli-chat-proxy.grok.com/v1/settings"

func fetchGrokUsageHTTP(ctx context.Context, accessToken string) (*grokUsageBundle, error) {
	return fetchGrokUsageHTTPWithClient(ctx, nil, accessToken, nil)
}

func fetchGrokUsageHTTPWithHeaders(ctx context.Context, accessToken string, customHeaders map[string]string) (*grokUsageBundle, error) {
	return fetchGrokUsageHTTPWithClient(ctx, nil, accessToken, customHeaders)
}

func fetchGrokUsageHTTPWithClient(ctx context.Context, client *http.Client, accessToken string, customHeaders map[string]string) (*grokUsageBundle, error) {
	if strings.TrimSpace(accessToken) == "" && (customHeaders == nil || len(customHeaders) == 0) {
		return nil, errors.New("missing access token")
	}
	if client == nil {
		var err error
		client, err = security.NewAllowlistClient(8*time.Second, "cli-chat-proxy.grok.com")
		if err != nil {
			return nil, err
		}
	}
	billing, err := grokDoGETBilling(ctx, client, accessToken, customHeaders)
	if err != nil {
		return nil, err
	}
	bundle := &grokUsageBundle{Billing: billing}
	// Settings is best-effort: tier label only. A settings failure must not
	// hide a successful billing response.
	if settings, err := grokDoGETSettings(ctx, client, accessToken, customHeaders); err == nil {
		bundle.Settings = settings
	}
	return bundle, nil
}

func grokDoGETBilling(ctx context.Context, client *http.Client, accessToken string, customHeaders map[string]string) (*grokBillingResponse, error) {
	body, err := grokDoGET(ctx, client, grokBillingURL, accessToken, customHeaders)
	if err != nil {
		return nil, err
	}
	var out grokBillingResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("invalid billing response: %w", err)
	}
	return &out, nil
}

func grokDoGETSettings(ctx context.Context, client *http.Client, accessToken string, customHeaders map[string]string) (*grokSettingsResponse, error) {
	body, err := grokDoGET(ctx, client, grokSettingsURL, accessToken, customHeaders)
	if err != nil {
		return nil, err
	}
	var out grokSettingsResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("invalid settings response: %w", err)
	}
	return &out, nil
}

func grokDoGET(ctx context.Context, client *http.Client, endpoint, accessToken string, customHeaders map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(accessToken) != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	req.Header.Set("X-XAI-Token-Auth", "xai-grok-cli")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Decade/0.1")
	applyCustomHeaders(req, customHeaders)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, errors.New("unauthorized — re-run `grok login`")
	case http.StatusForbidden:
		return nil, errors.New("forbidden")
	case http.StatusTooManyRequests:
		return nil, errors.New("rate limited; try again in a minute")
	default:
		return nil, fmt.Errorf("grok returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return nil, err
	}
	return body, nil
}

func sanitizeGrokErrMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	for _, prefix := range []string{"Bearer ", "bearer "} {
		if i := strings.Index(msg, prefix); i >= 0 {
			msg = msg[:i] + "[redacted]"
		}
	}
	return msg
}
