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

const CursorProviderID = "cursor"

type Cursor struct {
	client          *http.Client
	credentialsFile string
}

func NewCursor(credentialsFile ...string) (*Cursor, error) {
	client, err := security.NewAllowlistClient(8*time.Second, "cursor.com", "www.cursor.com")
	if err != nil {
		return nil, err
	}
	path := ""
	if len(credentialsFile) > 0 {
		path = strings.TrimSpace(credentialsFile[0])
	}
	return &Cursor{client: client, credentialsFile: path}, nil
}

func (c *Cursor) ID() string { return CursorProviderID }

type cursorUsageWindow struct {
	Enabled   bool  `json:"enabled"`
	Used      int64 `json:"used"`
	Limit     int64 `json:"limit"`
	Remaining int64 `json:"remaining"`
}

type cursorUsagePlan struct {
	Enabled         bool    `json:"enabled"`
	AutoPercentUsed float64 `json:"autoPercentUsed"`
	APIPercentUsed  float64 `json:"apiPercentUsed"`
}

type cursorUsageSummary struct {
	BillingCycleEnd string `json:"billingCycleEnd"`
	MembershipType  string `json:"membershipType"`
	IndividualUsage struct {
		Overall  *cursorUsageWindow `json:"overall,omitempty"`
		Plan     *cursorUsagePlan   `json:"plan,omitempty"`
		OnDemand *cursorUsageWindow `json:"onDemand,omitempty"`
	} `json:"individualUsage"`
	TeamUsage struct {
		OnDemand *cursorUsageWindow `json:"onDemand,omitempty"`
	} `json:"teamUsage"`
}

type cursorCredentialStore struct {
	Active   string `json:"activeAccountId"`
	Accounts map[string]struct {
		SessionToken string `json:"sessionToken"`
	} `json:"accounts"`
}

func (c *Cursor) Fetch(ctx context.Context, now time.Time) (domain.QuotaCard, error) {
	card := domain.QuotaCard{
		Provider:    CursorProviderID,
		DisplayName: "Cursor",
		Status:      domain.QuotaStatusNotConfigured,
		Detail:      "Sign in with Cursor Agent to show subscription quota.",
		Quotas:      []domain.QuotaWindow{},
	}
	token, source := resolveCursorToken(c.credentialsFile)
	if token == "" {
		return card, nil
	}
	summary, err := c.fetch(ctx, token)
	if err != nil {
		card.Source = source
		card.Detail = sanitizeProviderError(err)
		return card, err
	}
	fetchedAt := now.UTC()
	expiresAt := fetchedAt.Add(5 * time.Minute)
	card.Status = domain.QuotaStatusAvailable
	card.Source = "cursor.com/api"
	card.SourceState = PlanSourceStateConfirmed
	card.Plan = summary.MembershipType
	card.FetchedAt = &fetchedAt
	card.ExpiresAt = &expiresAt
	card.Quotas = cursorQuotaWindows(summary, now)
	card.Detail = ""
	return card, nil
}

func resolveCursorToken(credentialsFile string) (string, string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", ""
	}
	paths := []string{strings.TrimSpace(credentialsFile)}
	defaultPath := filepath.Join(home, "Library", "Application Support", "Decade", "cursor-credentials.json")
	if len(paths) == 0 || paths[0] != defaultPath {
		paths = append(paths, defaultPath)
	}
	for _, path := range paths {
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var store cursorCredentialStore
		if json.Unmarshal(data, &store) != nil {
			continue
		}
		if item, ok := store.Accounts[store.Active]; ok && strings.TrimSpace(item.SessionToken) != "" {
			return normalizeCursorToken(item.SessionToken), "manual"
		}
		for _, item := range store.Accounts {
			if strings.TrimSpace(item.SessionToken) != "" {
				return normalizeCursorToken(item.SessionToken), "manual"
			}
		}
	}
	data, err := os.ReadFile(filepath.Join(home, ".config", "cursor", "auth.json"))
	if err != nil {
		return "", ""
	}
	var auth struct {
		AccessToken string `json:"accessToken"`
	}
	if json.Unmarshal(data, &auth) != nil {
		return "", ""
	}
	return normalizeCursorToken(auth.AccessToken), "cursor-agent"
}

func normalizeCursorToken(value string) string {
	return strings.TrimSpace(strings.ReplaceAll(value, "%3A%3A", "::"))
}

func cursorJWTPortion(token string) string {
	if index := strings.Index(token, "::"); index >= 0 {
		return strings.TrimSpace(token[index+2:])
	}
	return token
}

func (c *Cursor) fetch(ctx context.Context, token string) (*cursorUsageSummary, error) {
	type attempt struct {
		cookie bool
		bearer bool
	}
	for _, candidate := range []attempt{{cookie: true}, {cookie: true, bearer: true}, {bearer: true}} {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://cursor.com/api/usage-summary", nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("Accept", "application/json")
		request.Header.Set("Referer", "https://www.cursor.com/settings")
		request.Header.Set("User-Agent", "Decade/0.1")
		if candidate.cookie {
			request.AddCookie(&http.Cookie{Name: "WorkosCursorSessionToken", Value: token})
		}
		if candidate.bearer {
			request.Header.Set("Authorization", "Bearer "+cursorJWTPortion(token))
		}
		response, err := c.client.Do(request)
		if err != nil {
			return nil, err
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 64<<10))
		_ = response.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if response.StatusCode == http.StatusOK {
			var summary cursorUsageSummary
			if json.Unmarshal(body, &summary) == nil {
				return &summary, nil
			}
		}
		if response.StatusCode == http.StatusTooManyRequests {
			return nil, errors.New("Cursor quota API is rate limited")
		}
	}
	return nil, fmt.Errorf("Cursor authentication expired; sign in again")
}

func cursorQuotaWindows(summary *cursorUsageSummary, now time.Time) []domain.QuotaWindow {
	if summary == nil {
		return nil
	}
	reset := parseCursorReset(summary.BillingCycleEnd)
	makePercent := func(key, label string, used float64) domain.QuotaWindow {
		used = clampPercent(used)
		return domain.QuotaWindow{
			Key: key, Label: label, UsedPercent: used, RemainingPercent: 100 - used, ResetsAt: reset,
		}
	}
	if summary.IndividualUsage.Plan != nil && summary.IndividualUsage.Plan.Enabled {
		return []domain.QuotaWindow{
			makePercent(PlanQuotaCursorAutoComposer, "Auto", summary.IndividualUsage.Plan.AutoPercentUsed),
			makePercent(PlanQuotaCursorAPIUsage, "API", summary.IndividualUsage.Plan.APIPercentUsed),
		}
	}
	var output []domain.QuotaWindow
	addWindow := func(key, label string, window *cursorUsageWindow) {
		if window == nil || !window.Enabled || window.Limit <= 0 {
			return
		}
		used := float64(window.Used) / float64(window.Limit) * 100
		output = append(output, makePercent(key, label, used))
	}
	addWindow(PlanQuotaCursorAutoComposer, "Individual", summary.IndividualUsage.Overall)
	if summary.IndividualUsage.OnDemand != nil {
		addWindow(PlanQuotaCursorAPIUsage, "On-demand", summary.IndividualUsage.OnDemand)
	} else {
		addWindow(PlanQuotaCursorAPIUsage, "Team", summary.TeamUsage.OnDemand)
	}
	_ = now
	return output
}

func parseCursorReset(raw string) *time.Time {
	value, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(raw))
	if err != nil {
		return nil
	}
	value = value.UTC()
	return &value
}
