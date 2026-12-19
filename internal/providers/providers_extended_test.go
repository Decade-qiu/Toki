package providers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/decade-app/decade/internal/domain"
	"github.com/decade-app/decade/internal/security"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func writeTestCreds(t *testing.T, providers map[string]ProviderCredential) *CredentialStore {
	t.Helper()
	path := filepath.Join(t.TempDir(), "provider-credentials.json")
	raw, err := json.Marshal(ProviderCredentialsFile{
		SchemaVersion: 1,
		Providers:     providers,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return NewCredentialStore(path)
}

func TestCredentialStoreCanonicalKeyAndHeaders(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "provider-credentials.json")
	payload := `{
		"schema_version": 1,
		"providers": {
			"claude_code": {"token": "tok-abc", "headers": {"X-Test": "ok", "Host": "evil.example", "Bad\r\nKey": "x", "X-CRLF": "a\r\nb"}},
			"zai": {"api_key": "z-key", "region": "cn", "organization": "org-1", "project": "proj-1"}
		}
	}`
	if err := os.WriteFile(path, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewCredentialStore(path)
	claude := store.Get(ClaudeProviderID)
	if claude.Secret() != "tok-abc" {
		t.Fatalf("claude secret = %q, want tok-abc", claude.Secret())
	}
	req, _ := http.NewRequest(http.MethodGet, "https://api.anthropic.com/api/oauth/usage", nil)
	applyCustomHeaders(req, claude.Headers)
	if got := req.Header.Get("X-Test"); got != "ok" {
		t.Fatalf("X-Test = %q, want ok", got)
	}
	if req.Header.Get("Host") != "" || req.Header.Get("X-CRLF") != "" {
		t.Fatalf("unsafe headers were applied: %+v", req.Header)
	}
	zai := store.Get(ZAIProviderID)
	endpoint, host := zaiEndpoint(zai)
	if host != "open.bigmodel.cn" || endpoint != "https://open.bigmodel.cn/api/monitor/usage/quota/limit?type=2" {
		t.Fatalf("zaiEndpoint = (%q, %q)", endpoint, host)
	}
}

func TestValidateLoopbackBaseURL(t *testing.T) {
	t.Parallel()
	for _, valid := range []string{"https://127.0.0.1:42123", "http://localhost:8080/", "https://[::1]:42123"} {
		if _, err := validateLoopbackBaseURL(valid); err != nil {
			t.Fatalf("expected valid loopback URL %q, got %v", valid, err)
		}
	}
	for _, invalid := range []string{"https://example.com:443", "https://127.0.0.1", "ftp://127.0.0.1:1234", ""} {
		if _, err := validateLoopbackBaseURL(invalid); err == nil {
			t.Fatalf("expected error for %q", invalid)
		}
	}
}

func TestNormalizeCursorTokenPrependsSub(t *testing.T) {
	t.Parallel()
	claims, _ := json.Marshal(map[string]string{"sub": "auth0|user_01K123"})
	jwt := "hdr." + base64.RawURLEncoding.EncodeToString(claims) + ".sig"
	if got := normalizeCursorToken(jwt); got != "user_01K123::"+jwt {
		t.Fatalf("normalizeCursorToken(bare jwt) = %q, want %q", got, "user_01K123::"+jwt)
	}
	if got := normalizeCursorToken("u1%3A%3A" + jwt); got != "u1::"+jwt {
		t.Fatalf("normalizeCursorToken(encoded) = %q", got)
	}
	if got := normalizeCursorToken("WorkosCursorSessionToken=u1%3A%3A" + jwt); got != "u1::"+jwt {
		t.Fatalf("normalizeCursorToken(cookie-prefixed) = %q", got)
	}
	if got := normalizeCursorCookieHeader("u1::" + jwt); got != "WorkosCursorSessionToken=u1::"+jwt {
		t.Fatalf("normalizeCursorCookieHeader(raw) = %q", got)
	}
}

func TestCursorQuotaWindowsAndCookieOnlyFetch(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)

	// Plan with totalPercentUsed only (no auto/api split) + on-demand enabled.
	var summary cursorUsageSummary
	if err := json.Unmarshal([]byte(`{
		"billingCycleEnd": "2027-01-01T00:00:00.000Z",
		"membershipType": "pro",
		"individualUsage": {
			"plan": {"enabled": true, "used": 1200, "limit": 2000, "totalPercentUsed": 60.0},
			"onDemand": {"enabled": true, "used": 500, "limit": 2000}
		}
	}`), &summary); err != nil {
		t.Fatal(err)
	}
	windows := cursorQuotaWindows(&summary, now)
	if len(windows) != 2 || windows[0].Label != "Plan" || windows[0].UsedPercent != 60 || windows[1].Label != "On-demand" || windows[1].UsedPercent != 25 {
		t.Fatalf("cursor windows (total+onDemand) = %+v", windows)
	}

	// Plan with auto/api split + on-demand enabled keeps all 3 windows with unique keys.
	var splitSummary cursorUsageSummary
	if err := json.Unmarshal([]byte(`{
		"billingCycleEnd": "2027-01-01T00:00:00.000Z",
		"membershipType": "ultra",
		"individualUsage": {
			"plan": {"enabled": true, "autoPercentUsed": 42.0, "apiPercentUsed": 10.0},
			"onDemand": {"enabled": true, "used": 200, "limit": 1000}
		}
	}`), &splitSummary); err != nil {
		t.Fatal(err)
	}
	splitWindows := cursorQuotaWindows(&splitSummary, now)
	if len(splitWindows) != 3 || splitWindows[0].UsedPercent != 42 || splitWindows[1].UsedPercent != 10 || splitWindows[2].Key != "cursor_on_demand" || splitWindows[2].UsedPercent != 20 {
		t.Fatalf("cursor windows (split+onDemand) = %+v", splitWindows)
	}

	// Cookie-only configuration (no Token) must actually call /api/usage-summary with normalized cookie.
	store := writeTestCreds(t, map[string]ProviderCredential{
		"cursor": {Cookie: "user_01::jwt-token"},
	})
	var gotCookie string
	c := &Cursor{
		creds: store,
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			gotCookie = req.Header.Get("Cookie")
			return jsonResponse(http.StatusOK, `{"membershipType":"pro","billingCycleEnd":"2027-01-01T00:00:00Z","individualUsage":{"plan":{"enabled":true,"totalPercentUsed":35}}}`), nil
		})},
	}
	card, err := c.Fetch(context.Background(), now)
	if err != nil {
		t.Fatalf("Cursor cookie-only Fetch failed: %v", err)
	}
	if gotCookie != "WorkosCursorSessionToken=user_01::jwt-token" {
		t.Fatalf("Cursor Cookie header = %q", gotCookie)
	}
	if card.Status != domain.QuotaStatusAvailable || card.Plan != "pro" || len(card.Quotas) != 1 || card.Quotas[0].UsedPercent != 35 {
		t.Fatalf("Cursor card = %+v", card)
	}
}

func TestClaudeOAuthParsingAndHeaders(t *testing.T) {
	t.Parallel()
	tok, plan := parseClaudeOAuthPayload([]byte(`{"claudeAiOauth":{"accessToken":"sk-ant-oat01-x","subscriptionType":"max","rateLimitTier":"default_claude_max_5x"}}`))
	if tok != "sk-ant-oat01-x" || plan != "max 5x" {
		t.Fatalf("parsed = (%q, %q)", tok, plan)
	}
	five := 42.5
	seven := 12.0
	limit := 5000.0
	usedCredits := 1250.0
	windows := claudeOAuthQuotaWindows(&claudeOAuthUsageResponse{
		FiveHour: &claudeOAuthWindow{Utilization: &five, ResetsAt: "2026-12-20T10:00:00.528743+00:00"},
		SevenDay: &claudeOAuthWindow{Utilization: &seven, ResetsAt: "2026-12-25T10:00:00Z"},
		ExtraUsage: &struct {
			IsEnabled    bool     `json:"is_enabled"`
			Utilization  *float64 `json:"utilization"`
			MonthlyLimit *float64 `json:"monthly_limit"`
			UsedCredits  *float64 `json:"used_credits"`
		}{IsEnabled: true, MonthlyLimit: &limit, UsedCredits: &usedCredits},
	})
	if len(windows) != 3 || windows[0].Key != "five_hour" || windows[0].UsedPercent != 42.5 || windows[0].ResetsAt == nil || windows[2].Key != "extra_usage" || windows[2].UsedPercent != 25 {
		t.Fatalf("unexpected claude windows: %+v", windows)
	}

	var gotUA, gotBeta, gotCT string
	store := writeTestCreds(t, map[string]ProviderCredential{"claude_code": {Token: "sk-ant-oat01-live"}})
	provider := &Claude{
		creds: store,
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			gotUA = req.Header.Get("User-Agent")
			gotBeta = req.Header.Get("anthropic-beta")
			gotCT = req.Header.Get("Content-Type")
			return jsonResponse(http.StatusOK, `{"five_hour":{"utilization":20,"resets_at":"2026-12-20T10:00:00Z"}}`), nil
		})},
	}
	card, err := provider.Fetch(context.Background(), time.Now())
	if err != nil {
		t.Fatalf("Claude Fetch failed: %v", err)
	}
	if gotUA != claudeDefaultUserAgent || gotBeta != claudeOAuthBetaHeader || gotCT != "application/json" {
		t.Fatalf("Claude headers = (ua=%q, beta=%q, ct=%q)", gotUA, gotBeta, gotCT)
	}
	if card.Status != domain.QuotaStatusAvailable || len(card.Quotas) != 1 {
		t.Fatalf("Claude card = %+v", card)
	}
}

func TestClaudeConfigDirAndStatuslineFractionalReset(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfgDir)
	credPath := filepath.Join(cfgDir, ".credentials.json")
	if err := os.WriteFile(credPath, []byte(`{"claudeAiOauth":{"accessToken":"sk-ant-oat01-cfg","subscriptionType":"pro"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	tok, plan, source := resolveClaudeOAuthToken(ProviderCredential{})
	if tok != "sk-ant-oat01-cfg" || plan != "pro" || source != "credentials-file" {
		t.Fatalf("resolveClaudeOAuthToken = (%q, %q, %q)", tok, plan, source)
	}

	used := 30.0
	wins := claudeQuotaWindows(claudeStatusline{
		FiveHourUsedPercent: &used,
		FiveHourResetsAt:    "2026-12-20T10:00:00.123456Z",
	})
	if len(wins) != 1 || wins[0].ResetsAt == nil {
		t.Fatalf("statusline fractional reset failed: %+v", wins)
	}
}

func TestCopilotQuotaWindowsSkipsInactiveSnapshots(t *testing.T) {
	t.Parallel()
	hasFalse := false
	hasTrue := true
	windows := copilotQuotaWindows(&copilotUserResponse{
		QuotaResetDateUTC: "2027-01-01T00:00:00.000Z",
		QuotaSnapshots: map[string]copilotQuotaSnapshot{
			"chat":                 {Entitlement: 200, Remaining: 150, HasQuota: &hasTrue},
			"completions":          {Entitlement: 2000, Remaining: 2000, Unlimited: true, HasQuota: &hasTrue},
			"premium_interactions": {Entitlement: 0, Remaining: 0, PercentRemaining: 0, HasQuota: &hasFalse},
		},
	})
	if len(windows) != 1 || windows[0].Key != "chat" || windows[0].UsedPercent != 25 {
		t.Fatalf("unexpected copilot windows: %+v", windows)
	}
}

func TestWindsurfLanguageServerCreditsAndDiscovery(t *testing.T) {
	t.Parallel()

	// Real Windsurf PlanStatus: availablePromptCredits is the total pool (centi-credits),
	// usedPromptCredits is consumed, and omitted used*Credits means 0% used.
	ws := &windsurfUserStatusResponse{}
	wsRaw := `{"userStatus":{"email":"dev@example.com","planStatus":{"planEnd":"2027-01-01T00:00:00Z","availablePromptCredits":50000,"usedPromptCredits":12500,"availableFlexCredits":25000,"planInfo":{"planName":"Pro","monthlyPromptCredits":50000}}}}`
	if err := json.Unmarshal([]byte(wsRaw), ws); err != nil {
		t.Fatal(err)
	}
	w := windsurfQuotaWindows(ws)
	if len(w) != 2 || w[0].Key != "prompt_credits" || w[0].UsedPercent != 25 || w[1].Key != "flex_credits" || w[1].UsedPercent != 0 {
		t.Fatalf("windsurf windows = %+v", w)
	}

	if got := parseWindsurfAuthStatusAPIKey(`{"apiKey":"sk-ws-01-secret","name":"dev"}`); got != "sk-ws-01-secret" {
		t.Fatalf("parseWindsurfAuthStatusAPIKey = %q", got)
	}

	// Process discovery filters by UID, excludes Antigravity, and extracts --csrf_token.
	psOut := strings.Join([]string{
		"501 101 /Applications/Antigravity.app/Contents/Resources/bin/language_server --csrf_token=agy-tok",
		"502 102 /Applications/Windsurf.app/Contents/Resources/bin/language_server_macos_arm --ide_name windsurf --csrf_token=other-user",
		"501 103 /Applications/Windsurf.app/Contents/Resources/bin/language_server_macos_arm --ide_name windsurf --csrf_token=ws-csrf-123",
	}, "\n")
	targets := windsurfTargetsFromProcessList(context.Background(), psOut, 501, func(_ context.Context, pid int) []int {
		if pid == 103 {
			return []int{43210}
		}
		return nil
	})
	if len(targets) != 2 || targets[0].baseURL != "https://127.0.0.1:43210" || targets[0].csrfToken != "ws-csrf-123" {
		t.Fatalf("windsurf targets = %+v", targets)
	}

	// End-to-end verification of LanguageServerService/GetUserStatus path, CSRF header, and metadata.apiKey.
	var gotPath, gotCSRF, gotAPIKey string
	store := writeTestCreds(t, map[string]ProviderCredential{
		"windsurf": {BaseURL: "https://127.0.0.1:43210", CSRFToken: "csrf-live", APIKey: "sk-ws-01-live"},
	})
	provider := &Windsurf{
		creds: store,
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			gotPath = req.URL.Path
			gotCSRF = req.Header.Get("X-Codeium-Csrf-Token")
			body, _ := io.ReadAll(req.Body)
			var payload struct {
				Metadata struct {
					APIKey string `json:"apiKey"`
				} `json:"metadata"`
			}
			_ = json.Unmarshal(body, &payload)
			gotAPIKey = payload.Metadata.APIKey
			return jsonResponse(http.StatusOK, wsRaw), nil
		})},
	}
	card, err := provider.Fetch(context.Background(), time.Now())
	if err != nil {
		t.Fatalf("Windsurf Fetch failed: %v", err)
	}
	if gotPath != windsurfLanguageServerPath || gotCSRF != "csrf-live" || gotAPIKey != "sk-ws-01-live" {
		t.Fatalf("windsurf request = (path=%q, csrf=%q, apiKey=%q)", gotPath, gotCSRF, gotAPIKey)
	}
	if card.Status != domain.QuotaStatusAvailable || card.Plan != "Pro" || len(card.Quotas) != 2 {
		t.Fatalf("windsurf card = %+v", card)
	}
}

func TestZedCurrentUsageCookieAndFetch(t *testing.T) {
	t.Parallel()
	if got := normalizeZedCookie("abc123session"); got != "zed.session=abc123session" {
		t.Fatalf("normalizeZedCookie(raw) = %q", got)
	}
	if got := normalizeZedCookie("zed.session=abc123"); got != "zed.session=abc123" {
		t.Fatalf("normalizeZedCookie(prefixed) = %q", got)
	}

	store := writeTestCreds(t, map[string]ProviderCredential{
		"zed": {Cookie: "raw-session-val", Token: "42 tok-secret"},
	})
	var gotBillingCookie, gotMeAuth string
	provider := &Zed{
		creds: store,
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Path {
			case "/frontend/billing/usage":
				gotBillingCookie = req.Header.Get("Cookie")
				return jsonResponse(http.StatusOK, `{
					"plan": "token_based_zed_pro",
					"current_usage": {
						"token_spend": {"spend_in_cents": 250, "limit_in_cents": 1000},
						"edit_predictions": {"used": 10, "limit": 50}
					}
				}`), nil
			case "/client/users/me":
				gotMeAuth = req.Header.Get("Authorization")
				return jsonResponse(http.StatusOK, `{
					"user": {"username": "octocat"},
					"plan": "zed_pro",
					"subscription_period": {"ended_at": "2027-01-01T00:00:00Z"}
				}`), nil
			default:
				return jsonResponse(http.StatusNotFound, `{}`), nil
			}
		})},
	}
	card, err := provider.Fetch(context.Background(), time.Now())
	if err != nil {
		t.Fatalf("Zed Fetch failed: %v", err)
	}
	if gotBillingCookie != "zed.session=raw-session-val" || gotMeAuth != "42 tok-secret" {
		t.Fatalf("Zed headers = (cookie=%q, auth=%q)", gotBillingCookie, gotMeAuth)
	}
	if card.Status != domain.QuotaStatusAvailable || card.Account != "octocat" || len(card.Quotas) != 2 {
		t.Fatalf("Zed card = %+v", card)
	}
	if card.Quotas[0].UsedPercent != 25 || card.Quotas[0].ResetsAt == nil || card.Quotas[1].UsedPercent != 20 {
		t.Fatalf("Zed quotas = %+v", card.Quotas)
	}
}

func TestZAIQuotaLimitsAndAuthRetry(t *testing.T) {
	t.Setenv("BIGMODEL_API_KEY", "zhipu-key-123")
	t.Setenv("ZAI_API_KEY", "")
	t.Setenv("ZHIPU_API_KEY", "")

	var seenHosts, seenAuths []string
	provider := &ZAI{
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			seenHosts = append(seenHosts, req.URL.Host)
			seenAuths = append(seenAuths, req.Header.Get("Authorization"))
			if len(seenAuths) == 1 {
				// Simulate HTTP 200 with application-level auth error on raw key.
				return jsonResponse(http.StatusOK, `{"code":1001,"msg":"Invalid token","success":false}`), nil
			}
			return jsonResponse(http.StatusOK, `{
				"code": 200,
				"success": true,
				"data": {
					"level": "pro",
					"limits": [
						{"type":"TOKENS_LIMIT","unit":3,"number":5,"percentage":16,"nextResetTime":1777819631597},
						{"type":"CREDIT_LIMIT","unit":6,"number":1,"usage":1000,"currentValue":250,"nextResetTime":1778262784969},
						{"type":"TIME_LIMIT","unit":5,"number":1,"percentage":25,"nextResetTime":1780336384978}
					]
				}
			}`), nil
		})},
	}
	card, err := provider.Fetch(context.Background(), time.Now())
	if err != nil {
		t.Fatalf("ZAI Fetch failed: %v", err)
	}
	if len(seenHosts) != 2 || seenHosts[0] != "open.bigmodel.cn" || seenAuths[0] != "zhipu-key-123" || seenAuths[1] != "Bearer zhipu-key-123" {
		t.Fatalf("ZAI requests = (hosts=%v, auths=%v)", seenHosts, seenAuths)
	}
	if len(card.Quotas) != 3 || card.Quotas[0].Key != "five_hour" || card.Quotas[1].Key != "seven_day" || card.Quotas[1].UsedPercent != 25 || card.Quotas[2].Key != "monthly_tools" {
		t.Fatalf("zai windows = %+v", card.Quotas)
	}
}

func TestOpenRouterResetFallbackAnd401ShortCircuit(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 19, 15, 30, 0, 0, time.UTC) // Saturday

	if r := openRouterNextReset("daily", now); r == nil || !r.Equal(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("daily reset = %v", r)
	}
	if r := openRouterNextReset("weekly", now); r == nil || !r.Equal(time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("weekly reset = %v", r)
	}
	if r := openRouterNextReset("monthly", now); r == nil || !r.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("monthly reset = %v", r)
	}

	// Standard key: /credits returns 403 -> falls back to /key with limit_reset.
	store := writeTestCreds(t, map[string]ProviderCredential{"openrouter": {APIKey: "sk-or-standard"}})
	provider := &OpenRouter{
		creds: store,
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path == "/api/v1/credits" {
				return jsonResponse(http.StatusForbidden, `{"error":"forbidden"}`), nil
			}
			return jsonResponse(http.StatusOK, `{"data":{"usage":10,"usage_monthly":2.5,"limit":10,"limit_remaining":7.5,"limit_reset":"monthly"}}`), nil
		})},
	}
	card, err := provider.Fetch(context.Background(), now)
	if err != nil {
		t.Fatalf("OpenRouter standard key Fetch failed: %v", err)
	}
	if card.Status != domain.QuotaStatusAvailable || len(card.Quotas) != 1 || card.Quotas[0].Label != "Monthly" || card.Quotas[0].UsedPercent != 25 || card.Quotas[0].ResetsAt == nil {
		t.Fatalf("OpenRouter card = %+v", card)
	}

	// Invalid key: /credits returns 401 -> stops immediately without calling /key.
	calls := 0
	badProvider := &OpenRouter{
		creds: store,
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			calls++
			return jsonResponse(http.StatusUnauthorized, `{"error":"unauthorized"}`), nil
		})},
	}
	badCard, badErr := badProvider.Fetch(context.Background(), now)
	if badErr == nil || badCard.Status != domain.QuotaStatusError || calls != 1 {
		t.Fatalf("OpenRouter 401 short-circuit failed: calls=%d status=%q err=%v", calls, badCard.Status, badErr)
	}
}

func TestTraeConsumerEnterpriseAndWorkBuddyFetch(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)

	// Trae consumer sends require_usage=true and retries intl if CN returns non-zero code.
	traeStore := writeTestCreds(t, map[string]ProviderCredential{"trae": {Token: "jwt-trae", Region: "cn"}})
	var traeBodies []string
	var traeHosts []string
	traeProvider := &Trae{
		creds: traeStore,
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			b, _ := io.ReadAll(req.Body)
			traeBodies = append(traeBodies, string(b))
			traeHosts = append(traeHosts, req.URL.Host)
			if req.URL.Host == traeCNHost {
				return jsonResponse(http.StatusOK, `{"code":401,"msg":"wrong region"}`), nil
			}
			return jsonResponse(http.StatusOK, `{
				"code": 0,
				"data": {
					"user_ent_usage": {
						"user_entitlement_pack_list": [
							{"entitlement_base_info":{"product_name":"Pro","end_time":1798761600,"quota":{"credits_limit":1000}},"usage":{"credits_amount":250}},
							{"display_desc":"Monthly","entitlement_base_info":{"product_type":1,"quota":{"basic_usage_limit":20}},"usage":{"basic_usage_amount":5}}
						]
					}
				}
			}`), nil
		})},
	}
	traeCard, err := traeProvider.Fetch(context.Background(), now)
	if err != nil {
		t.Fatalf("Trae consumer Fetch failed: %v", err)
	}
	if len(traeHosts) != 2 || traeHosts[1] != traeIntlSGHost || !strings.Contains(traeBodies[0], `"require_usage":true`) {
		t.Fatalf("Trae consumer requests = (hosts=%v, bodies=%v)", traeHosts, traeBodies)
	}
	if traeCard.Plan != "Pro" || len(traeCard.Quotas) != 2 || traeCard.Quotas[0].UsedPercent != 25 || traeCard.Quotas[1].UsedPercent != 25 {
		t.Fatalf("Trae consumer card = %+v", traeCard)
	}

	// Trae Enterprise combines get_personal_quota + get_user_model_usage + get_personal_core_data.
	entStore := writeTestCreds(t, map[string]ProviderCredential{"trae": {Token: "jwt-ent", Region: "enterprise"}})
	entProvider := &Trae{
		creds: entStore,
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(req.URL.Path, "get_personal_quota"):
				return jsonResponse(http.StatusOK, `{"code":0,"data":{"user_model_quota":{"seat_pool_currency_quota":100,"paygo_currency_quota":50}}}`), nil
			case strings.HasSuffix(req.URL.Path, "get_user_model_usage"):
				return jsonResponse(http.StatusOK, `{"code":0,"data":{"seat_total_cost_currency":null,"extra_total_cost_currency":10,"user_usage_list":[{"in_seat_detail":{"chat_usage_details":[{"model_name":"m1","total_cost_currency":25},{"model_name":"m2","total_cost_currency":15}]}}]}}`), nil
			case strings.HasSuffix(req.URL.Path, "get_personal_core_data"):
				return jsonResponse(http.StatusOK, `{"code":0,"data":{"ResetTime":"2027-01-01T00:00:00Z"}}`), nil
			default:
				return jsonResponse(http.StatusNotFound, `{}`), nil
			}
		})},
	}
	entCard, err := entProvider.Fetch(context.Background(), now)
	if err != nil {
		t.Fatalf("Trae enterprise Fetch failed: %v", err)
	}
	if len(entCard.Quotas) != 2 || entCard.Quotas[0].UsedPercent != 40 || entCard.Quotas[0].ResetsAt == nil || entCard.Quotas[1].UsedPercent != 20 {
		t.Fatalf("Trae enterprise card = %+v", entCard)
	}

	// WorkBuddy summary + Packages (capital P, high-precision strings) + nested Response.Data.Accounts.
	wbPlan, wbw, _ := parseWorkBuddyResponse([]byte(`{"code":0,"data":{"tier":"Pro","credits":{"totalAvailable":750,"consumed":250}}}`))
	if wbPlan != "Pro" || len(wbw) != 1 || wbw[0].UsedPercent != 25 {
		t.Fatalf("workbuddy summary = (%q, %+v)", wbPlan, wbw)
	}
	wbPlan2, wbp, _ := parseWorkBuddyResponse([]byte(`{"code":0,"data":{"PlanName":"Pro Monthly","Packages":[{"PackageName":"Monthly Base","CycleTotalCapacity":"1000.000000","CycleRemainCapacity":"600.000000","CapacityType":4,"CycleEndTime":"2027-01-01T00:00:00Z"}]}}`))
	if wbPlan2 != "Pro Monthly" || len(wbp) != 1 || wbp[0].Label != "Monthly Base" || wbp[0].UsedPercent != 40 {
		t.Fatalf("workbuddy Packages = (%q, %+v)", wbPlan2, wbp)
	}
	_, wba, _ := parseWorkBuddyResponse([]byte(`{"code":0,"data":{"Response":{"Data":{"Accounts":[{"ProductCode":"p_tcaca","CycleCapacitySizePrecise":"200.0","CycleCapacityRemain":{"Precise":"50.0"},"ExpireTime":"2027-01-01T00:00:00Z"}]}}}}`))
	if len(wba) != 1 || wba[0].Label != "p_tcaca" || wba[0].UsedPercent != 75 || wba[0].ResetsAt == nil {
		t.Fatalf("workbuddy nested Accounts = %+v", wba)
	}

	// WorkBuddy Fetch tries summary first, skips code!=0, and accepts cookie auth.
	wbStore := writeTestCreds(t, map[string]ProviderCredential{"workbuddy": {Cookie: "session=wb-cookie", Region: "cn"}})
	var wbURLs []string
	var wbCookie string
	wbProvider := &WorkBuddy{
		creds: wbStore,
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			wbURLs = append(wbURLs, req.URL.String())
			wbCookie = req.Header.Get("Cookie")
			if len(wbURLs) == 1 {
				return jsonResponse(http.StatusOK, `{"code":401,"msg":"try next"}`), nil
			}
			return jsonResponse(http.StatusOK, `{"code":0,"data":{"Response":{"Data":{"Accounts":[{"ProductCode":"p_tcaca","CycleCapacitySizePrecise":"100","CycleCapacityRemain":{"Precise":"25"}}]}}}}`), nil
		})},
	}
	wbCard, err := wbProvider.Fetch(context.Background(), now)
	if err != nil {
		t.Fatalf("WorkBuddy Fetch failed: %v", err)
	}
	if wbCookie != "session=wb-cookie" || len(wbURLs) != 2 || wbCard.Status != domain.QuotaStatusAvailable || len(wbCard.Quotas) != 1 || wbCard.Quotas[0].UsedPercent != 75 {
		t.Fatalf("WorkBuddy Fetch unexpected: urls=%v card=%+v", wbURLs, wbCard)
	}

	// Grok supports creditUsagePercent + currentPeriod.end fallback.
	pct := 37.5
	gq := grokQuotasFromResponse(&grokBillingResponse{
		CreditUsagePercent: &pct,
		CurrentPeriod:      &grokPeriod{End: "2027-01-01T00:00:00Z"},
	}, now)
	if len(gq) != 1 || gq[0].UsedPercent != 37.5 || gq[0].ResetsAt != "2027-01-01T00:00:00Z" {
		t.Fatalf("grok creditUsagePercent = %+v", gq)
	}

	// Verify Trae storage token + host + deviceId extraction from stringified JSON.
	tmp := t.TempDir()
	storage := filepath.Join(tmp, "storage.json")
	if err := os.WriteFile(storage, []byte(`{"iCubeAuthInfo://icube.cloudide":"{\"token\":\"jwt-xyz\",\"host\":\"https://api-us-east.trae.ai\",\"deviceId\":\"dev-9\"}"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	tok, host, devID, enc := readTraeStorageAuth(storage)
	if tok != "jwt-xyz" || host != "api-us-east.trae.ai" || devID != "dev-9" || enc {
		t.Fatalf("readTraeStorageAuth = (%q, %q, %q, %v)", tok, host, devID, enc)
	}

	// Verify all provider hosts strictly enforce HTTPS allowlist.
	client, err := security.NewAllowlistClient(0,
		"api.anthropic.com", "api.github.com", "openrouter.ai",
		"api.z.ai", "open.bigmodel.cn",
		"api.trae.cn", "api-sg-central.trae.ai", "api-us-east.trae.ai", "console.enterprise.trae.cn",
		"copilot.tencent.com", "www.codebuddy.cn", "www.workbuddy.cn", "www.codebuddy.ai",
		"cloud.zed.dev",
	)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, "http://openrouter.ai/api/v1/credits", nil)
	if _, err := client.Do(req); err == nil {
		t.Fatal("plain HTTP unexpectedly allowed")
	}
	req, _ = http.NewRequest(http.MethodGet, "https://unlisted.example.com/", nil)
	if _, err := client.Do(req); err == nil {
		t.Fatal("unlisted host unexpectedly allowed")
	}
}

func TestWorkBuddyAndTraeEncryptedDetection(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)

	tok, reg, host, uid, enc, exp := parseWorkBuddyAuthDetails([]byte(`{"auth":{"domain":"www.workbuddy.cn","uid":"u-42","expiresAt":1798722675417,"accessToken":{"$wbEncrypted":1,"envelope":"abc"}}}`), now)
	if tok != "" || reg != "cn" || host != "www.workbuddy.cn" || uid != "u-42" || !enc || exp {
		t.Fatalf("encrypted workbuddy = (%q, %q, %q, %q, %v, %v)", tok, reg, host, uid, enc, exp)
	}

	tok, reg, enc, exp = parseWorkBuddyAuthFile([]byte(`{"auth":{"domain":"www.codebuddy.ai","expiresAt":1796045898876,"accessToken":"plain-tok"}}`), now)
	if tok != "plain-tok" || reg != "intl" || enc || !exp {
		t.Fatalf("expired plaintext workbuddy = (%q, %q, %v, %v)", tok, reg, enc, exp)
	}

	tmp := t.TempDir()
	storage := filepath.Join(tmp, "storage.json")
	if err := os.WriteFile(storage, []byte(`{"iCubeAuthInfo://icube.cloudide":"dGMFEAAAAAA="}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if gotTok, gotEnc := readTraeStorageTokenState(storage); gotTok != "" || !gotEnc {
		t.Fatalf("trae encrypted = (%q, %v)", gotTok, gotEnc)
	}
}
