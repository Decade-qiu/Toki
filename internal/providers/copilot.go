package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/domain"
	"github.com/decade-app/decade/internal/security"
)

const (
	CopilotProviderID = "copilot"
	copilotUserURL    = "https://api.github.com/copilot_internal/user"
)

type Copilot struct {
	client *http.Client
	creds  *CredentialStore
}

func NewCopilot(creds ...*CredentialStore) (*Copilot, error) {
	client, err := security.NewAllowlistClient(8*time.Second, "api.github.com")
	if err != nil {
		return nil, err
	}
	var store *CredentialStore
	if len(creds) > 0 {
		store = creds[0]
	}
	return &Copilot{client: client, creds: store}, nil
}

func (c *Copilot) ID() string { return CopilotProviderID }

type copilotQuotaSnapshot struct {
	Entitlement      float64 `json:"entitlement"`
	Remaining        float64 `json:"remaining"`
	QuotaRemaining   float64 `json:"quota_remaining"`
	PercentRemaining float64 `json:"percent_remaining"`
	Unlimited        bool    `json:"unlimited"`
	HasQuota         *bool   `json:"has_quota"`
	QuotaResetAt     int64   `json:"quota_reset_at"`
}

type copilotUserResponse struct {
	Login             string                          `json:"login"`
	CopilotPlan       string                          `json:"copilot_plan"`
	QuotaResetDate    string                          `json:"quota_reset_date"`
	QuotaResetDateUTC string                          `json:"quota_reset_date_utc"`
	QuotaSnapshots    map[string]copilotQuotaSnapshot `json:"quota_snapshots"`
}

func (c *Copilot) Fetch(ctx context.Context, now time.Time) (domain.QuotaCard, error) {
	card := domain.QuotaCard{
		Provider:    CopilotProviderID,
		DisplayName: "GitHub Copilot",
		Status:      domain.QuotaStatusNotConfigured,
		Detail:      "Sign in with GitHub Copilot CLI / VS Code or add a token in Settings.",
		Quotas:      []domain.QuotaWindow{},
	}
	cred := c.creds.Get(CopilotProviderID)
	token, source := resolveCopilotToken(cred)
	if token == "" && cred.HeaderValue("Authorization") == "" {
		return card, nil
	}
	resp, err := c.fetch(ctx, token, cred.Headers)
	if err != nil {
		card.Source = source
		card.Detail = sanitizeCopilotErr(err)
		return card, err
	}
	fetchedAt := now.UTC()
	expiresAt := fetchedAt.Add(5 * time.Minute)
	card.Status = domain.QuotaStatusAvailable
	card.Source = "api.github.com"
	card.SourceState = PlanSourceStateConfirmed
	card.Plan = strings.TrimSpace(resp.CopilotPlan)
	card.Account = strings.TrimSpace(resp.Login)
	card.FetchedAt = &fetchedAt
	card.ExpiresAt = &expiresAt
	card.Quotas = copilotQuotaWindows(resp)
	if len(card.Quotas) == 0 {
		card.Detail = "Plan active (unlimited or no metered quota windows reported)."
	} else {
		card.Detail = ""
	}
	return card, nil
}

func resolveCopilotToken(cred ProviderCredential) (string, string) {
	if manual := cred.Secret(); manual != "" {
		return manual, "manual"
	}
	for _, env := range []string{"COPILOT_GITHUB_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			return v, "env"
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		for _, rel := range []string{
			filepath.Join(".config", "github-copilot", "apps.json"),
			filepath.Join(".config", "github-copilot", "hosts.json"),
		} {
			if tok := readCopilotOAuthJSON(filepath.Join(home, rel)); tok != "" {
				return tok, "github-copilot"
			}
		}
		if tok := readCopilotCLIConfig(filepath.Join(home, ".copilot", "config.json")); tok != "" {
			return tok, "copilot-cli"
		}
	}
	if tok := readGHCLIToken(); tok != "" {
		return tok, "gh-cli"
	}
	return "", ""
}

func readCopilotOAuthJSON(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var entries map[string]struct {
		OAuthToken string `json:"oauth_token"`
	}
	if json.Unmarshal(data, &entries) != nil {
		return ""
	}
	for host, entry := range entries {
		if strings.Contains(host, "github.com") && strings.TrimSpace(entry.OAuthToken) != "" {
			return strings.TrimSpace(entry.OAuthToken)
		}
	}
	for _, entry := range entries {
		if strings.TrimSpace(entry.OAuthToken) != "" {
			return strings.TrimSpace(entry.OAuthToken)
		}
	}
	return ""
}

func readCopilotCLIConfig(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var cfg map[string]any
	if json.Unmarshal(data, &cfg) != nil {
		return ""
	}
	for _, key := range []string{"oauth_token", "token", "access_token", "github_token"} {
		if s, ok := cfg[key].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func readGHCLIToken() string {
	ghPath, err := exec.LookPath("gh")
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ghPath, "auth", "token").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (c *Copilot) fetch(ctx context.Context, token string, customHeaders map[string]string) (*copilotUserResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, copilotUserURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Editor-Version", "vscode/1.99.0")
	req.Header.Set("Editor-Plugin-Version", "copilot/1.250.0")
	req.Header.Set("User-Agent", "GitHubCopilotChat/0.26.7")
	if strings.TrimSpace(token) != "" {
		req.Header.Set("Authorization", "token "+strings.TrimSpace(token))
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
		return nil, errors.New("Copilot authentication expired; sign in again")
	case http.StatusTooManyRequests:
		return nil, errors.New("Copilot quota API is rate limited")
	default:
		return nil, fmt.Errorf("Copilot quota API returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, err
	}
	var output copilotUserResponse
	if err := json.Unmarshal(body, &output); err != nil {
		return nil, fmt.Errorf("decode Copilot quota response: %w", err)
	}
	return &output, nil
}

func copilotQuotaWindows(resp *copilotUserResponse) []domain.QuotaWindow {
	if resp == nil || len(resp.QuotaSnapshots) == 0 {
		return []domain.QuotaWindow{}
	}
	defaultReset := parseFlexibleTime(resp.QuotaResetDateUTC)
	if defaultReset == nil {
		defaultReset = parseFlexibleTime(resp.QuotaResetDate)
	}
	order := []struct {
		key   string
		label string
	}{
		{"premium_interactions", "Premium"},
		{"chat", "Chat"},
		{"completions", "Completions"},
	}
	windows := []domain.QuotaWindow{}
	for _, spec := range order {
		snap, ok := resp.QuotaSnapshots[spec.key]
		if !ok {
			continue
		}
		if snap.Unlimited {
			continue
		}
		if snap.HasQuota != nil && !*snap.HasQuota && snap.Entitlement <= 0 {
			continue
		}
		if snap.Entitlement <= 0 && snap.PercentRemaining <= 0 {
			continue
		}
		var remainingPct float64
		if snap.Entitlement > 0 {
			rem := snap.Remaining
			if rem == 0 && snap.QuotaRemaining > 0 {
				rem = snap.QuotaRemaining
			}
			remainingPct = clampPercent((rem / snap.Entitlement) * 100)
		} else {
			remainingPct = clampPercent(snap.PercentRemaining)
		}
		reset := unixAutoReset(snap.QuotaResetAt)
		if reset == nil {
			reset = defaultReset
		}
		windows = append(windows, domain.QuotaWindow{
			Key:              spec.key,
			Label:            spec.label,
			UsedPercent:      clampPercent(100 - remainingPct),
			RemainingPercent: remainingPct,
			ResetsAt:         reset,
		})
	}
	return windows
}

func sanitizeCopilotErr(err error) string {
	if err == nil {
		return ""
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "auth") || strings.Contains(lower, "expired") {
		return "Copilot authentication expired; sign in again or update token in Settings."
	}
	if strings.Contains(lower, "rate limit") {
		return "Copilot quota API is rate limited."
	}
	return "Could not refresh GitHub Copilot quota."
}
