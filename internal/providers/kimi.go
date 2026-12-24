package providers

// plan_kimi.go detects Kimi Code CLI OAuth credentials and fetches the user's
// normalized usage state from `api.kimi.com/coding/v1/usages`.
//
// Privacy guardrails:
//   - We only read ~/.kimi-code/credentials/kimi-code.json (or
//     $KIMI_HOME/credentials/kimi-code.json). We never read browser cookies.
//   - The OAuth bearer is sent in-process to api.kimi.com / auth.kimi.com only.
//     Endpoint hosts are hard-coded; there is no env knob that redirects the
//     bearer to an arbitrary third-party host.
//   - The bearer is never uploaded to a Decade backend or written to logs.
//   - On access-token expiry we refresh via auth.kimi.com and rewrite the local
//     credentials file (atomic replace), matching kimi-code's own behavior.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/security"
)

const (
	kimiCodeUsagesURL      = "https://api.kimi.com/coding/v1/usages"
	kimiCodeOAuthTokenURL  = "https://auth.kimi.com/api/oauth/token"
	kimiCodeOAuthClientID  = "17e5f671-d194-4dfb-9706-5516cb48c098"
	kimiCodeCredentialName = "kimi-code.json"
	kimiCodeTokenSkew      = 60 * time.Second
)

type kimiCodeCredentials struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresAt    int64  `json:"expires_at"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
	TokenType    string `json:"token_type"`
}

type kimiCodeUsageAmount struct {
	Limit     string `json:"limit"`
	Used      string `json:"used"`
	Remaining string `json:"remaining"`
	ResetTime string `json:"resetTime"`
}

type kimiCodeUsageWindow struct {
	Duration int    `json:"duration"`
	TimeUnit string `json:"timeUnit"`
}

type kimiCodeUsageLimit struct {
	Window kimiCodeUsageWindow `json:"window"`
	Detail kimiCodeUsageAmount `json:"detail"`
}

type kimiCodeUsagesResponse struct {
	User struct {
		UserID     string `json:"userId"`
		Region     string `json:"region"`
		Membership struct {
			Level string `json:"level"`
		} `json:"membership"`
	} `json:"user"`
	Usage   kimiCodeUsageAmount  `json:"usage"`
	Limits  []kimiCodeUsageLimit `json:"limits"`
	SubType string               `json:"subType"`
}

func kimiCodeCredentialCandidates() []string {
	out := []string{}
	if v := strings.TrimSpace(os.Getenv("KIMI_HOME")); v != "" {
		out = append(out, filepath.Join(v, "credentials", kimiCodeCredentialName))
	}
	home, _ := os.UserHomeDir()
	if home != "" {
		out = append(out, filepath.Join(home, ".kimi-code", "credentials", kimiCodeCredentialName))
	}
	return out
}

// LoadKimiCodePlan resolves Kimi Code OAuth credentials and fetches quota from
// api.kimi.com. fetcher is injected so tests do not reach the upstream
// endpoint; production callers pass nil. liveFetch mirrors other plan
// adapters: when false, a "subscription detected" card is returned without a
// network round-trip.
func LoadKimiCodePlan(now time.Time, liveFetch bool, fetcher func(ctx context.Context, accessToken string) (*kimiCodeUsagesResponse, error)) PlanProviderResult {
	return LoadKimiCodePlanWithContext(context.Background(), now, liveFetch, fetcher)
}

func LoadKimiCodePlanWithContext(parentCtx context.Context, now time.Time, liveFetch bool, fetcher func(ctx context.Context, accessToken string) (*kimiCodeUsagesResponse, error)) PlanProviderResult {
	return loadKimiCodePlanWithClient(parentCtx, now, liveFetch, nil, fetcher)
}

func loadKimiCodePlanWithClient(parentCtx context.Context, now time.Time, liveFetch bool, client *http.Client, fetcher func(ctx context.Context, accessToken string) (*kimiCodeUsagesResponse, error)) PlanProviderResult {
	card := MenubarPlanCard{
		Provider:    PlanProviderKimiCode,
		DisplayName: "Kimi Code",
		Status:      PlanStatusNotConfigured,
		Detail:      "Sign in via `kimi login` to track your subscription quota.",
	}

	path := firstExistingFile(kimiCodeCredentialCandidates())
	if path == "" {
		return PlanProviderResult{Card: card}
	}
	creds, err := loadKimiCodeCredentials(path)
	if err != nil {
		card.Status = PlanStatusError
		card.Detail = "could not read Kimi Code credentials"
		return PlanProviderResult{Card: card, Err: fmt.Errorf("kimi credentials: %w", err)}
	}
	if strings.TrimSpace(creds.AccessToken) == "" && strings.TrimSpace(creds.RefreshToken) == "" {
		return PlanProviderResult{Card: card}
	}

	if !liveFetch {
		card.Status = PlanStatusSupported
		card.Source = "credentials"
		card.Detail = "Subscription detected, but live quota refresh is unavailable in this run."
		return PlanProviderResult{Card: card}
	}

	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(parentCtx, 8*time.Second)
	defer cancel()

	if fetcher == nil {
		fetcher = func(reqCtx context.Context, accessToken string) (*kimiCodeUsagesResponse, error) {
			return fetchKimiCodeUsagesHTTPWithClient(reqCtx, client, accessToken)
		}
	}

	access, err := ensureKimiCodeAccessToken(ctx, path, creds, now, client)
	if err != nil {
		card.Status = PlanStatusError
		card.Source = "credentials"
		card.Detail = sanitizeKimiCodeErrMessage(err)
		return PlanProviderResult{Card: card, Err: fmt.Errorf("kimi auth: %w", err)}
	}

	resp, err := fetcher(ctx, access)
	if err != nil {
		// One refresh retry on unauthorized — the token may have expired between
		// the local skew check and the upstream call.
		if isKimiUnauthorized(err) && strings.TrimSpace(creds.RefreshToken) != "" {
			refreshed, refreshErr := refreshKimiCodeCredentials(ctx, path, creds, client)
			if refreshErr == nil {
				resp, err = fetcher(ctx, refreshed.AccessToken)
			}
		}
	}
	if err != nil {
		card.Status = PlanStatusError
		card.Source = "credentials"
		card.Detail = sanitizeKimiCodeErrMessage(err)
		return PlanProviderResult{Card: card, Err: fmt.Errorf("kimi usage: %w", err)}
	}

	card.Status = PlanStatusSupported
	card.Source = "api.kimi.com/coding"
	card.Plan = kimiCodePlanLabel(resp)
	card.Account = strings.TrimSpace(resp.User.UserID)
	card.Quotas = kimiCodeQuotasFromResponse(resp, now)
	card.Detail = ""
	card = stampPlanCard(card, card.Source, PlanSourceStateConfirmed, now, now)
	return PlanProviderResult{Card: card}
}

func loadKimiCodeCredentials(path string) (*kimiCodeCredentials, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var creds kimiCodeCredentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, err
	}
	return &creds, nil
}

func ensureKimiCodeAccessToken(ctx context.Context, path string, creds *kimiCodeCredentials, now time.Time, client *http.Client) (string, error) {
	access := strings.TrimSpace(creds.AccessToken)
	if access != "" && !kimiCodeTokenExpired(creds, now) {
		return access, nil
	}
	if strings.TrimSpace(creds.RefreshToken) == "" {
		if access == "" {
			return "", errors.New("missing access token")
		}
		return access, nil
	}
	refreshed, err := refreshKimiCodeCredentials(ctx, path, creds, client)
	if err != nil {
		if access != "" {
			// Prefer a best-effort expired token over failing hard when refresh
			// is temporarily unavailable; upstream 401 will still surface.
			return access, nil
		}
		return "", err
	}
	return refreshed.AccessToken, nil
}

func kimiCodeTokenExpired(creds *kimiCodeCredentials, now time.Time) bool {
	if creds == nil || creds.ExpiresAt <= 0 {
		return false
	}
	return !now.Before(time.Unix(creds.ExpiresAt, 0).Add(-kimiCodeTokenSkew))
}

func refreshKimiCodeCredentials(parentCtx context.Context, path string, creds *kimiCodeCredentials, client *http.Client) (*kimiCodeCredentials, error) {
	if creds == nil || strings.TrimSpace(creds.RefreshToken) == "" {
		return nil, errors.New("refresh token missing")
	}
	if client == nil {
		var err error
		client, err = security.NewAllowlistClient(8*time.Second, "api.kimi.com", "auth.kimi.com")
		if err != nil {
			return nil, err
		}
	}
	form := url.Values{}
	form.Set("client_id", kimiCodeOAuthClientID)
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", strings.TrimSpace(creds.RefreshToken))

	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(parentCtx, 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, kimiCodeOAuthTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Decade/0.1")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oauth refresh HTTP %d", resp.StatusCode)
	}
	var token kimiCodeCredentials
	if err := json.Unmarshal(body, &token); err != nil {
		return nil, err
	}
	if strings.TrimSpace(token.AccessToken) == "" {
		return nil, errors.New("oauth refresh returned empty access token")
	}
	if token.RefreshToken == "" {
		token.RefreshToken = creds.RefreshToken
	}
	if token.ExpiresAt <= 0 {
		if token.ExpiresIn > 0 {
			token.ExpiresAt = time.Now().Unix() + token.ExpiresIn
		} else {
			token.ExpiresAt = time.Now().Add(15 * time.Minute).Unix()
		}
	}
	if token.Scope == "" {
		token.Scope = creds.Scope
	}
	if token.TokenType == "" {
		token.TokenType = "Bearer"
	}
	if err := writeKimiCodeCredentials(path, &token); err != nil {
		// Still return the refreshed token for this process even if we cannot
		// persist — the next fetch can refresh again.
		return &token, nil
	}
	*creds = token
	return &token, nil
}

func writeKimiCodeCredentials(path string, creds *kimiCodeCredentials) error {
	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func fetchKimiCodeUsagesHTTP(ctx context.Context, accessToken string) (*kimiCodeUsagesResponse, error) {
	return fetchKimiCodeUsagesHTTPWithClient(ctx, nil, accessToken)
}

func fetchKimiCodeUsagesHTTPWithClient(ctx context.Context, client *http.Client, accessToken string) (*kimiCodeUsagesResponse, error) {
	if strings.TrimSpace(accessToken) == "" {
		return nil, errors.New("missing access token")
	}
	if client == nil {
		var err error
		client, err = security.NewAllowlistClient(8*time.Second, "api.kimi.com", "auth.kimi.com")
		if err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, kimiCodeUsagesURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Decade/0.1")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, errKimiUnauthorized
	case http.StatusForbidden:
		return nil, errors.New("forbidden")
	case http.StatusTooManyRequests:
		return nil, errors.New("rate limited; try again in a minute")
	default:
		return nil, fmt.Errorf("kimi returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return nil, err
	}
	var out kimiCodeUsagesResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

var errKimiUnauthorized = errors.New("unauthorized — re-run `kimi login`")

func isKimiUnauthorized(err error) bool {
	return errors.Is(err, errKimiUnauthorized)
}

func kimiCodeQuotasFromResponse(resp *kimiCodeUsagesResponse, now time.Time) []MenubarPlanQuota {
	if resp == nil {
		return nil
	}
	out := []MenubarPlanQuota{}
	for _, lim := range resp.Limits {
		if !kimiCodeIsFiveHourWindow(lim.Window) {
			continue
		}
		out = append(out, kimiCodeQuotaFromAmount(PlanQuotaFiveHour, "5h", lim.Detail, now))
	}
	if resp.Usage.Limit != "" || resp.Usage.Used != "" || resp.Usage.Remaining != "" {
		out = append(out, kimiCodeQuotaFromAmount(PlanQuotaSevenDay, "7d", resp.Usage, now))
	}
	return out
}

func kimiCodeIsFiveHourWindow(w kimiCodeUsageWindow) bool {
	unit := strings.ToUpper(strings.TrimSpace(w.TimeUnit))
	switch unit {
	case "TIME_UNIT_MINUTE", "MINUTE", "MINUTES":
		return w.Duration == 300
	case "TIME_UNIT_HOUR", "HOUR", "HOURS":
		return w.Duration == 5
	case "TIME_UNIT_SECOND", "SECOND", "SECONDS":
		return w.Duration == 5*60*60
	}
	return false
}

func kimiCodeQuotaFromAmount(key, label string, amount kimiCodeUsageAmount, now time.Time) MenubarPlanQuota {
	limit := kimiCodeParseFloat(amount.Limit)
	used := kimiCodeParseFloat(amount.Used)
	remaining := kimiCodeParseFloat(amount.Remaining)

	var usedPct, remainingPct float64
	switch {
	case limit > 0:
		if amount.Used != "" {
			usedPct = (used / limit) * 100
		} else if amount.Remaining != "" {
			usedPct = ((limit - remaining) / limit) * 100
		}
		if amount.Remaining != "" {
			remainingPct = (remaining / limit) * 100
		} else {
			remainingPct = 100 - usedPct
		}
	case amount.Remaining != "" && amount.Used != "":
		total := remaining + used
		if total > 0 {
			usedPct = (used / total) * 100
			remainingPct = (remaining / total) * 100
		}
	}

	q := MenubarPlanQuota{
		Key:              key,
		Label:            label,
		UsedPercent:      usedPct,
		RemainingPercent: remainingPct,
	}
	if reset := strings.TrimSpace(amount.ResetTime); reset != "" {
		if t, err := time.Parse(time.RFC3339Nano, reset); err == nil {
			q.ResetsAt = t.UTC().Format(time.RFC3339)
			q.Stale = now.After(t.Add(time.Minute))
		} else if t, err := time.Parse(time.RFC3339, reset); err == nil {
			q.ResetsAt = t.UTC().Format(time.RFC3339)
			q.Stale = now.After(t.Add(time.Minute))
		} else {
			q.ResetsAt = reset
		}
	}
	return safeNormalizeQuota(q)
}

func kimiCodeParseFloat(raw string) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

func kimiCodePlanLabel(resp *kimiCodeUsagesResponse) string {
	if resp == nil {
		return ""
	}
	level := strings.TrimSpace(resp.User.Membership.Level)
	level = strings.TrimPrefix(level, "LEVEL_")
	level = strings.ToLower(level)
	sub := strings.TrimSpace(resp.SubType)
	sub = strings.TrimPrefix(sub, "TYPE_")
	sub = strings.ToLower(sub)
	switch {
	case level != "" && sub != "":
		return level + "/" + sub
	case level != "":
		return level
	case sub != "":
		return sub
	}
	return ""
}

func sanitizeKimiCodeErrMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	msg = strings.ReplaceAll(msg, "\n", " ")
	if len(msg) > 160 {
		msg = msg[:157] + "..."
	}
	return msg
}
