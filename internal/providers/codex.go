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
	"strings"
	"time"

	"github.com/decade-app/decade/internal/domain"
	"github.com/decade-app/decade/internal/security"
)

const (
	CodexProviderID       = "codex"
	codexUsagePrimaryURL  = "https://chatgpt.com/backend-api/wham/usage"
	codexUsageFallbackURL = "https://chatgpt.com/api/codex/usage"
)

type Codex struct {
	client *http.Client
}

func NewCodex() (*Codex, error) {
	client, err := security.NewAllowlistClient(8*time.Second, "chatgpt.com")
	if err != nil {
		return nil, err
	}
	return &Codex{client: client}, nil
}

func (c *Codex) ID() string {
	return CodexProviderID
}

type codexAuth struct {
	OpenAIAPIKey string `json:"OPENAI_API_KEY"`
	Tokens       struct {
		AccessToken string `json:"access_token"`
		AccountID   string `json:"account_id"`
	} `json:"tokens"`
}

type codexUsageWindow struct {
	UsedPercent        float64 `json:"used_percent"`
	ResetAtUnix        int64   `json:"reset_at"`
	LimitWindowSeconds int64   `json:"limit_window_seconds"`
}

type codexUsageResponse struct {
	PlanType  string `json:"plan_type"`
	RateLimit struct {
		PrimaryWindow   *codexUsageWindow `json:"primary_window"`
		SecondaryWindow *codexUsageWindow `json:"secondary_window"`
	} `json:"rate_limit"`
}

func (c *Codex) Fetch(ctx context.Context, now time.Time) (domain.QuotaCard, error) {
	card := domain.QuotaCard{
		Provider:    CodexProviderID,
		DisplayName: "Codex",
		Status:      domain.QuotaStatusNotConfigured,
		Detail:      "Sign in with `codex login` to show subscription quota.",
		Quotas:      []domain.QuotaWindow{},
	}
	path := codexAuthPath()
	if path == "" {
		return card, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		card.Detail = "Could not read Codex auth.json."
		return card, err
	}
	var auth codexAuth
	if err := json.Unmarshal(data, &auth); err != nil {
		card.Detail = "Codex auth.json is not valid JSON."
		return card, err
	}
	accessToken := strings.TrimSpace(auth.Tokens.AccessToken)
	if accessToken == "" {
		if strings.TrimSpace(auth.OpenAIAPIKey) != "" {
			card.Status = domain.QuotaStatusUnsupported
			card.Detail = "API-key accounts do not expose subscription quota."
		}
		return card, nil
	}

	response, err := c.fetch(ctx, codexUsagePrimaryURL, accessToken, auth.Tokens.AccountID)
	if errors.Is(err, errCodexNotFound) {
		response, err = c.fetch(ctx, codexUsageFallbackURL, accessToken, auth.Tokens.AccountID)
	}
	if err != nil {
		card.Detail = sanitizeProviderError(err)
		return card, err
	}

	fetchedAt := now.UTC()
	expiresAt := fetchedAt.Add(5 * time.Minute)
	card.Status = domain.QuotaStatusAvailable
	card.Plan = response.PlanType
	card.Source = "chatgpt.com"
	card.FetchedAt = &fetchedAt
	card.ExpiresAt = &expiresAt
	card.Detail = ""
	card.Quotas = codexQuotaWindows(response, now)
	return card, nil
}

var errCodexNotFound = errors.New("codex quota endpoint returned 404")

func (c *Codex) fetch(ctx context.Context, endpoint, accessToken, accountID string) (*codexUsageResponse, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "Decade/0.1")
	if accountID = strings.TrimSpace(accountID); accountID != "" {
		request.Header.Set("X-Account-Id", accountID)
		request.Header.Set("ChatClaude-Account-Id", accountID)
		request.Header.Set("ChatGPT-Account-Id", accountID)
	}
	response, err := c.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, errCodexNotFound
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errors.New("Codex authentication expired; run `codex login` again")
	case http.StatusTooManyRequests:
		return nil, errors.New("Codex quota API is rate limited")
	default:
		return nil, fmt.Errorf("Codex quota API returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return nil, err
	}
	var output codexUsageResponse
	if err := json.Unmarshal(body, &output); err != nil {
		return nil, fmt.Errorf("decode Codex quota response: %w", err)
	}
	return &output, nil
}

func codexAuthPath() string {
	var candidates []string
	if root := strings.TrimSpace(os.Getenv("CODEX_HOME")); root != "" {
		candidates = append(candidates, filepath.Join(root, "auth.json"))
	} else if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".codex", "auth.json"))
	}
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

func codexQuotaWindows(response *codexUsageResponse, now time.Time) []domain.QuotaWindow {
	if response == nil {
		return []domain.QuotaWindow{}
	}
	var quotas []domain.QuotaWindow
	for _, window := range []*codexUsageWindow{
		response.RateLimit.PrimaryWindow,
		response.RateLimit.SecondaryWindow,
	} {
		if window == nil {
			continue
		}
		label := fmt.Sprintf("%dh", window.LimitWindowSeconds/3600)
		key := label
		switch window.LimitWindowSeconds {
		case 5 * 60 * 60:
			key, label = "five_hour", "5 hours"
		case 7 * 24 * 60 * 60:
			key, label = "seven_day", "7 days"
		}
		used := clampPercent(window.UsedPercent)
		var resetsAt *time.Time
		if window.ResetAtUnix > 0 {
			reset := time.Unix(window.ResetAtUnix, 0).UTC()
			resetsAt = &reset
		}
		quotas = append(quotas, domain.QuotaWindow{
			Key:              key,
			Label:            label,
			UsedPercent:      used,
			RemainingPercent: 100 - used,
			ResetsAt:         resetsAt,
		})
	}
	return quotas
}

func clampPercent(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}

func sanitizeProviderError(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	lower := strings.ToLower(message)
	if strings.Contains(lower, "authentication") || strings.Contains(lower, "unauthorized") {
		return "Authentication expired; sign in to the Provider again."
	}
	if strings.Contains(lower, "rate limit") {
		return "Provider quota API is rate limited; showing local data."
	}
	return "Could not refresh quota from the Provider."
}
