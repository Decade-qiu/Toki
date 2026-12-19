package providers

import (
	"context"
	"encoding/base64"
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
	creds           *CredentialStore
}

func NewCursor(credentialsFile ...string) (*Cursor, error) {
	return NewCursorWithStore(nil, credentialsFile...)
}

func NewCursorWithStore(store *CredentialStore, credentialsFile ...string) (*Cursor, error) {
	client, err := security.NewAllowlistClient(8*time.Second, "cursor.com", "www.cursor.com")
	if err != nil {
		return nil, err
	}
	path := ""
	if len(credentialsFile) > 0 {
		path = strings.TrimSpace(credentialsFile[0])
	}
	return &Cursor{client: client, credentialsFile: path, creds: store}, nil
}

func (c *Cursor) ID() string { return CursorProviderID }

type cursorUsageWindow struct {
	Enabled   bool  `json:"enabled"`
	Used      int64 `json:"used"`
	Limit     int64 `json:"limit"`
	Remaining int64 `json:"remaining"`
}

type cursorUsagePlan struct {
	Enabled          bool     `json:"enabled"`
	Used             int64    `json:"used"`
	Limit            int64    `json:"limit"`
	Remaining        int64    `json:"remaining"`
	TotalPercentUsed *float64 `json:"totalPercentUsed,omitempty"`
	AutoPercentUsed  *float64 `json:"autoPercentUsed,omitempty"`
	APIPercentUsed   *float64 `json:"apiPercentUsed,omitempty"`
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

func (s *cursorUsageSummary) isPopulated() bool {
	if s == nil {
		return false
	}
	return strings.TrimSpace(s.MembershipType) != "" ||
		strings.TrimSpace(s.BillingCycleEnd) != "" ||
		s.IndividualUsage.Plan != nil ||
		s.IndividualUsage.Overall != nil ||
		s.IndividualUsage.OnDemand != nil ||
		s.TeamUsage.OnDemand != nil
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
	cred := c.creds.Get(CursorProviderID)
	token, source := resolveCursorTokenWithCred(c.credentialsFile, cred)
	rawCookie := strings.TrimSpace(cred.Cookie)
	if token == "" && rawCookie == "" && cred.HeaderValue("Cookie") == "" && cred.HeaderValue("Authorization") == "" {
		if source == "cursor-desktop-encrypted" {
			card.Source = source
			card.Detail = "Cursor Desktop token is encrypted (safeStorage); sign in with Cursor Agent or paste a session token in Settings."
		}
		return card, nil
	}
	if source == "" && (rawCookie != "" || cred.HeaderValue("Cookie") != "" || cred.HeaderValue("Authorization") != "") {
		source = "manual"
	}
	summary, err := c.fetch(ctx, token, cred)
	if err != nil {
		card.Status = domain.QuotaStatusError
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

func resolveCursorTokenWithCred(credentialsFile string, cred ProviderCredential) (string, string) {
	if manual := cred.Secret(); manual != "" {
		return normalizeCursorToken(manual), "manual"
	}
	return resolveCursorToken(credentialsFile)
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
	// Cursor Desktop stores its active session JWT in its own Application Support database.
	// Cursor 3.x+ wraps it in Electron safeStorage (`cursor-safe-storage:v1:...`); skip encrypted
	// blobs without accessing macOS Keychain so Cursor Agent or manual Settings tokens are used.
	sawEncryptedDesktop := false
	if tok := readCursorDesktopToken(home); tok != "" {
		if strings.HasPrefix(tok, "cursor-safe-") {
			sawEncryptedDesktop = true
		} else {
			return normalizeCursorToken(tok), "cursor-desktop"
		}
	}
	data, err := os.ReadFile(filepath.Join(home, ".config", "cursor", "auth.json"))
	if err != nil {
		if sawEncryptedDesktop {
			return "", "cursor-desktop-encrypted"
		}
		return "", ""
	}
	var auth struct {
		AccessToken string `json:"accessToken"`
	}
	if json.Unmarshal(data, &auth) != nil {
		if sawEncryptedDesktop {
			return "", "cursor-desktop-encrypted"
		}
		return "", ""
	}
	tok := normalizeCursorToken(auth.AccessToken)
	if tok == "" && sawEncryptedDesktop {
		return "", "cursor-desktop-encrypted"
	}
	return tok, "cursor-agent"
}

// normalizeCursorToken converts Cursor session values into the `userId::jwt` form
// required by WorkosCursorSessionToken cookies. Bare JWTs from state.vscdb or
// auth.json are prefixed with their JWT `sub` claim (stripping identity-provider
// prefixes such as `auth0|`).
func normalizeCursorToken(value string) string {
	token := strings.TrimSpace(value)
	if strings.HasPrefix(token, "WorkosCursorSessionToken=") {
		token = strings.TrimSpace(strings.TrimPrefix(token, "WorkosCursorSessionToken="))
	}
	token = strings.TrimSpace(strings.ReplaceAll(token, "%3A%3A", "::"))
	if token == "" {
		return ""
	}
	if strings.Contains(token, "::") {
		return token
	}
	if sub := decodeCursorJWTSub(token); sub != "" {
		return sub + "::" + token
	}
	return token
}

func normalizeCursorCookieHeader(raw string) string {
	cookie := strings.TrimSpace(raw)
	if cookie == "" {
		return ""
	}
	if !strings.Contains(cookie, "=") {
		return "WorkosCursorSessionToken=" + normalizeCursorToken(cookie)
	}
	return cookie
}

func decodeCursorJWTSub(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Sub string `json:"sub"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return ""
	}
	sub := strings.TrimSpace(claims.Sub)
	if idx := strings.LastIndex(sub, "|"); idx >= 0 {
		sub = strings.TrimSpace(sub[idx+1:])
	}
	return sub
}

func cursorJWTPortion(token string) string {
	if index := strings.Index(token, "::"); index >= 0 {
		return strings.TrimSpace(token[index+2:])
	}
	return token
}

func (c *Cursor) fetch(ctx context.Context, token string, cred ProviderCredential) (*cursorUsageSummary, error) {
	type attempt struct {
		cookie bool
		bearer bool
	}
	attempts := []attempt{{cookie: true}, {cookie: true, bearer: true}, {bearer: true}}
	if token == "" {
		attempts = []attempt{{cookie: false, bearer: false}}
	}
	for _, candidate := range attempts {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://cursor.com/api/usage-summary", nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("Accept", "application/json")
		request.Header.Set("Referer", "https://www.cursor.com/settings")
		request.Header.Set("User-Agent", "Decade/0.1")
		if candidate.cookie && token != "" {
			request.AddCookie(&http.Cookie{Name: "WorkosCursorSessionToken", Value: token})
		}
		if candidate.bearer && token != "" {
			request.Header.Set("Authorization", "Bearer "+cursorJWTPortion(token))
		}
		if rawCookie := normalizeCursorCookieHeader(cred.Cookie); rawCookie != "" {
			request.Header.Set("Cookie", rawCookie)
		}
		applyCustomHeaders(request, cred.Headers)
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
			if json.Unmarshal(body, &summary) == nil && summary.isPopulated() {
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
	var output []domain.QuotaWindow
	addWindow := func(key, label string, window *cursorUsageWindow) {
		if window == nil || !window.Enabled || window.Limit <= 0 {
			return
		}
		used := float64(window.Used) / float64(window.Limit) * 100
		output = append(output, makePercent(key, label, used))
	}

	if plan := summary.IndividualUsage.Plan; plan != nil && plan.Enabled {
		switch {
		case plan.AutoPercentUsed != nil || plan.APIPercentUsed != nil:
			if plan.AutoPercentUsed != nil {
				output = append(output, makePercent(PlanQuotaCursorAutoComposer, "Auto", *plan.AutoPercentUsed))
			}
			if plan.APIPercentUsed != nil {
				output = append(output, makePercent(PlanQuotaCursorAPIUsage, "API", *plan.APIPercentUsed))
			}
		case plan.TotalPercentUsed != nil:
			output = append(output, makePercent(PlanQuotaCursorAutoComposer, "Plan", *plan.TotalPercentUsed))
		case plan.Limit > 0:
			output = append(output, makePercent(PlanQuotaCursorAutoComposer, "Plan", float64(plan.Used)/float64(plan.Limit)*100))
		}
		onDemandKey := PlanQuotaCursorAPIUsage
		if hasQuotaKey(output, onDemandKey) {
			onDemandKey = "cursor_on_demand"
		}
		if summary.IndividualUsage.OnDemand != nil {
			addWindow(onDemandKey, "On-demand", summary.IndividualUsage.OnDemand)
		} else {
			addWindow(onDemandKey, "Team", summary.TeamUsage.OnDemand)
		}
		_ = now
		return output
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
	return parseFlexibleTime(raw)
}
