package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/domain"
	"github.com/decade-app/decade/internal/security"
)

const (
	WorkBuddyProviderID     = "workbuddy"
	workBuddyCNHost         = "www.codebuddy.cn"
	workBuddyWorkCNHost     = "www.workbuddy.cn"
	workBuddyTencentHost    = "copilot.tencent.com"
	workBuddyIntlHost       = "www.codebuddy.ai"
	workBuddySummaryPath    = "/billing/meter/get-user-resource-summary"
	workBuddyResourceV2Path = "/v2/billing/meter/get-user-resource"
)

type WorkBuddy struct {
	client *http.Client
	creds  *CredentialStore
}

func NewWorkBuddy(creds ...*CredentialStore) (*WorkBuddy, error) {
	client, err := security.NewAllowlistClient(8*time.Second, workBuddyTencentHost, workBuddyCNHost, workBuddyWorkCNHost, workBuddyIntlHost)
	if err != nil {
		return nil, err
	}
	var store *CredentialStore
	if len(creds) > 0 {
		store = creds[0]
	}
	return &WorkBuddy{client: client, creds: store}, nil
}

func (w *WorkBuddy) ID() string { return WorkBuddyProviderID }

type workBuddyAuthResolved struct {
	token  string
	region string
	host   string
	uid    string
	source string
}

func (w *WorkBuddy) Fetch(ctx context.Context, now time.Time) (domain.QuotaCard, error) {
	card := domain.QuotaCard{
		Provider:    WorkBuddyProviderID,
		DisplayName: "WorkBuddy",
		Status:      domain.QuotaStatusNotConfigured,
		Beta:        true,
		Detail:      "Sign in to WorkBuddy / CodeBuddy or add a Bearer token or Cookie in Settings.",
		Quotas:      []domain.QuotaWindow{},
	}

	cred := w.creds.Get(WorkBuddyProviderID)
	resolved := resolveWorkBuddyAuth(cred)
	cookie := strings.TrimSpace(cred.Cookie)
	if cookie == "" {
		cookie = cred.HeaderValue("Cookie")
	}
	if resolved.token == "" && cookie == "" && cred.HeaderValue("Authorization") == "" {
		if resolved.source == "workbuddy-encrypted" {
			card.Source = resolved.source
			card.Detail = "WorkBuddy token is encrypted ($wbEncrypted); paste Bearer token or Cookie in Settings."
		}
		return card, nil
	}

	region := strings.ToLower(strings.TrimSpace(cred.Region))
	if region == "" {
		region = resolved.region
	}
	type endpointSpec struct {
		url  string
		host string
	}
	var endpoints []endpointSpec
	seenURL := map[string]bool{}
	addHost := func(host string) {
		switch host {
		case workBuddyCNHost, workBuddyWorkCNHost, workBuddyTencentHost, workBuddyIntlHost:
		default:
			return
		}
		for _, path := range []string{workBuddySummaryPath, workBuddyResourceV2Path} {
			u := "https://" + host + path
			if seenURL[u] {
				continue
			}
			seenURL[u] = true
			endpoints = append(endpoints, endpointSpec{url: u, host: host})
		}
	}

	if strings.TrimSpace(cred.Region) == "" && resolved.host != "" {
		addHost(resolved.host)
	}
	if region == "intl" || region == "global" {
		addHost(workBuddyIntlHost)
		addHost(workBuddyCNHost)
		addHost(workBuddyTencentHost)
	} else {
		addHost(workBuddyCNHost)
		addHost(workBuddyTencentHost)
		addHost(workBuddyIntlHost)
	}

	var (
		lastErr      error
		emptySuccess *domain.QuotaCard
	)
	for _, ep := range endpoints {
		body, err := w.postJSON(ctx, ep.url, resolved.token, resolved.uid, cookie, cred.Headers)
		if err != nil {
			lastErr = err
			continue
		}
		if apiErr := checkWorkBuddyAPICode(body); apiErr != nil {
			lastErr = apiErr
			continue
		}
		plan, windows, detail := parseWorkBuddyResponse(body)
		fetchedAt := now.UTC()
		expiresAt := fetchedAt.Add(5 * time.Minute)
		candidate := card
		candidate.Status = domain.QuotaStatusAvailable
		candidate.Source = ep.host
		candidate.SourceState = PlanSourceStateConfirmed
		candidate.Plan = plan
		candidate.FetchedAt = &fetchedAt
		candidate.ExpiresAt = &expiresAt
		candidate.Quotas = windows
		candidate.Detail = detail
		if len(windows) > 0 {
			return candidate, nil
		}
		if emptySuccess == nil {
			c := candidate
			emptySuccess = &c
		}
	}

	if emptySuccess != nil {
		return *emptySuccess, nil
	}
	card.Status = domain.QuotaStatusError
	card.Source = resolved.source
	card.Detail = "Could not refresh WorkBuddy quota; check token and region in Settings."
	return card, lastErr
}

func resolveWorkBuddyToken(cred ProviderCredential) (token, region, source string) {
	r := resolveWorkBuddyAuth(cred)
	return r.token, r.region, r.source
}

func resolveWorkBuddyAuth(cred ProviderCredential) workBuddyAuthResolved {
	if manual := cred.Secret(); manual != "" {
		return workBuddyAuthResolved{token: manual, source: "manual"}
	}
	for _, env := range []string{"WORKBUDDY_AUTH_TOKEN", "CODEBUDDY_AUTH_TOKEN", "CODEBUDDY_API_KEY"} {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			return workBuddyAuthResolved{token: v, source: "env"}
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return workBuddyAuthResolved{}
	}
	candidates := []string{}
	if runtime.GOOS == "darwin" {
		authDir := filepath.Join(home, "Library", "Application Support", "CodeBuddyExtension", "Data", "Public", "auth")
		candidates = append(candidates,
			filepath.Join(authDir, "workbuddy-desktop.info"),
			filepath.Join(authDir, "workbuddy-desktop-ai.info"),
			filepath.Join(authDir, "Tencent-Cloud.coding-copilot.info"),
			filepath.Join(home, "Library", "Application Support", "WorkBuddy", "workbuddy-desktop.info"),
			filepath.Join(home, "Library", "Application Support", "CodeBuddy", "workbuddy-desktop.info"),
		)
	}
	candidates = append(candidates,
		filepath.Join(home, ".workbuddy", "workbuddy-desktop.info"),
		filepath.Join(home, ".codebuddy", "workbuddy-desktop.info"),
	)
	if matches, err := filepath.Glob(filepath.Join(home, ".codebuddy", "auth", "*.info")); err == nil {
		candidates = append(candidates, matches...)
	}

	sawEncrypted := false
	now := time.Now()
	var expiredFallback workBuddyAuthResolved
	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		tok, reg, host, uid, encrypted, expired := parseWorkBuddyAuthDetails(data, now)
		if encrypted {
			sawEncrypted = true
			continue
		}
		if tok == "" {
			continue
		}
		if expired {
			if expiredFallback.token == "" {
				expiredFallback = workBuddyAuthResolved{token: tok, region: reg, host: host, uid: uid, source: "workbuddy-local"}
			}
			continue
		}
		return workBuddyAuthResolved{token: tok, region: reg, host: host, uid: uid, source: "workbuddy-local"}
	}
	if sawEncrypted {
		return workBuddyAuthResolved{source: "workbuddy-encrypted"}
	}
	if expiredFallback.token != "" {
		return expiredFallback
	}
	return workBuddyAuthResolved{}
}

func parseWorkBuddyAuthFile(data []byte, now time.Time) (token, region string, encrypted, expired bool) {
	tok, reg, _, _, enc, exp := parseWorkBuddyAuthDetails(data, now)
	return tok, reg, enc, exp
}

func parseWorkBuddyAuthDetails(data []byte, now time.Time) (token, region, host, uid string, encrypted, expired bool) {
	var raw map[string]any
	if json.Unmarshal(data, &raw) != nil {
		return "", "", "", "", false, false
	}
	if auth, ok := raw["auth"].(map[string]any); ok {
		if domainVal, ok := auth["domain"].(string); ok {
			d := strings.ToLower(strings.TrimSpace(domainVal))
			host = normalizeWorkBuddyAllowlistedHost(d)
			if strings.Contains(d, "codebuddy.ai") || strings.Contains(d, "workbuddy.ai") {
				region = "intl"
			} else if strings.Contains(d, "workbuddy.cn") || strings.Contains(d, "codebuddy.cn") || strings.Contains(d, "tencent.com") {
				region = "cn"
			}
		}
		uid = extractNestedString(auth, "uid", "userId", "user_id", "accountUid", "account_uid")
		if expVal, ok := parseAnyFloat(auth["expiresAt"]); ok && expVal > 0 {
			if expTime := unixAutoReset(int64(expVal)); expTime != nil && now.After(*expTime) {
				expired = true
			}
		}
		if accObj, ok := auth["accessToken"].(map[string]any); ok {
			if _, hasEnc := accObj["$wbEncrypted"]; hasEnc {
				return "", region, host, uid, true, expired
			}
		}
		if accStr, ok := auth["accessToken"].(string); ok && strings.TrimSpace(accStr) != "" {
			return strings.TrimSpace(accStr), region, host, uid, false, expired
		}
	}
	if uid == "" {
		uid = extractNestedString(raw, "uid", "userId", "user_id", "accountUid", "account_uid")
	}
	if tok := extractNestedToken(raw); tok != "" {
		return tok, region, host, uid, false, expired
	}
	return "", region, host, uid, false, expired
}

func normalizeWorkBuddyAllowlistedHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	host := strings.ToLower(raw)
	if strings.Contains(host, "://") {
		if parsed, err := url.Parse(raw); err == nil && parsed.Hostname() != "" {
			host = strings.ToLower(parsed.Hostname())
		}
	} else {
		host = strings.TrimSuffix(strings.SplitN(host, "/", 2)[0], "/")
	}
	switch host {
	case workBuddyCNHost, workBuddyWorkCNHost, workBuddyTencentHost, workBuddyIntlHost:
		return host
	case "codebuddy.cn":
		return workBuddyCNHost
	case "workbuddy.cn":
		return workBuddyWorkCNHost
	case "codebuddy.ai":
		return workBuddyIntlHost
	default:
		return ""
	}
}

func (w *WorkBuddy) postJSON(ctx context.Context, endpoint, token, uid, cookie string, customHeaders map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader([]byte(`{}`)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Decade/0.1")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if uid != "" {
		req.Header.Set("X-Account-Uid", uid)
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	applyCustomHeaders(req, customHeaders)
	resp, err := w.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errors.New("WorkBuddy authentication expired")
	case http.StatusTooManyRequests:
		return nil, errors.New("WorkBuddy API rate limited")
	default:
		return nil, fmt.Errorf("WorkBuddy API returned HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 256<<10))
}

func checkWorkBuddyAPICode(body []byte) error {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return fmt.Errorf("decode WorkBuddy response: %w", err)
	}
	if codeVal, ok := parseAnyFloat(root["code"]); ok {
		code := int(codeVal)
		if code != 0 && code != 200 {
			return fmt.Errorf("WorkBuddy API returned code %d", code)
		}
	}
	return nil
}

func parseWorkBuddyResponse(body []byte) (plan string, windows []domain.QuotaWindow, detail string) {
	windows = []domain.QuotaWindow{}
	var root map[string]any
	if json.Unmarshal(body, &root) != nil {
		return "", windows, ""
	}
	data, ok := root["data"].(map[string]any)
	if !ok {
		data = root
	}
	for _, candidate := range []any{data["PlanName"], data["PlanCode"], data["tier"]} {
		if s, ok := candidate.(string); ok && strings.TrimSpace(s) != "" {
			plan = strings.TrimSpace(s)
			break
		}
	}
	if plan == "" {
		if sub, ok := data["subscription"].(map[string]any); ok {
			if p, ok := sub["planName"].(string); ok && strings.TrimSpace(p) != "" {
				plan = strings.TrimSpace(p)
			}
		}
	}

	// Summary payload shape (`credits.totalAvailable`, `credits.consumed`).
	if credits, ok := data["credits"].(map[string]any); ok {
		avail, okA := parseAnyFloat(credits["totalAvailable"])
		consumed, okC := parseAnyFloat(credits["consumed"])
		if okA && okC && (avail+consumed) > 0 {
			total := avail + consumed
			usedPct := clampPercent((consumed / total) * 100)
			windows = append(windows, domain.QuotaWindow{
				Key:              "credits",
				Label:            "Credits",
				UsedPercent:      usedPct,
				RemainingPercent: 100 - usedPct,
			})
			detail = fmt.Sprintf("%.0f / %.0f used", consumed, total)
			return plan, windows, detail
		}
	}

	// Detailed package list shape (`Packages`, `packages`, or nested `Response.Data.Accounts`).
	itemLists := collectWorkBuddyPackageLists(data)
	for _, items := range itemLists {
		var totalSum, remainSum float64
		for idx, item := range items {
			pkg, ok := item.(map[string]any)
			if !ok {
				continue
			}
			total, okT := firstWorkBuddyCapacity(pkg["CycleCapacitySizePrecise"], pkg["CycleTotalCapacity"], pkg["CycleCapacitySize"])
			if !okT || total <= 0 {
				continue
			}
			var used, remain float64
			if r, okR := firstWorkBuddyCapacity(pkg["CycleCapacityRemainPrecise"], pkg["CycleRemainCapacity"], pkg["CycleCapacityRemain"]); okR {
				remain = r
				used = total - remain
			} else if u, okU := firstWorkBuddyCapacity(pkg["CycleCapacityUsedPrecise"], pkg["CycleUsedCapacity"]); okU {
				used = u
				remain = total - used
			} else {
				continue
			}
			totalSum += total
			remainSum += remain
			label := workBuddyPackageLabel(pkg, idx)
			usedPct := clampPercent((used / total) * 100)
			var reset *time.Time
			for _, exp := range []any{pkg["CycleEndTime"], pkg["ExpireTime"], pkg["ExpiredTime"]} {
				if ts := parseAnyTime(exp); ts != nil {
					reset = ts
					break
				}
			}
			windows = append(windows, domain.QuotaWindow{
				Key:              fmt.Sprintf("pack_%d", idx),
				Label:            label,
				UsedPercent:      usedPct,
				RemainingPercent: 100 - usedPct,
				ResetsAt:         reset,
			})
		}
		if totalSum > 0 {
			detail = fmt.Sprintf("%.0f / %.0f used", totalSum-remainSum, totalSum)
			return plan, windows, detail
		}
	}

	if totalCredits, ok := parseAnyFloat(data["TotalCredits"]); ok && totalCredits > 0 {
		return plan, windows, fmt.Sprintf("%.0f credits available", totalCredits)
	}
	return plan, windows, "Connected to WorkBuddy, but no quota packages were reported."
}

func collectWorkBuddyPackageLists(data map[string]any) [][]any {
	var lists [][]any
	addFrom := func(m map[string]any) {
		if m == nil {
			return
		}
		for _, listKey := range []string{"Packages", "packages", "Accounts", "list", "resources", "data"} {
			if items, ok := m[listKey].([]any); ok && len(items) > 0 {
				lists = append(lists, items)
			}
		}
	}
	addFrom(data)
	if resp, ok := data["Response"].(map[string]any); ok {
		addFrom(resp)
		if inner, ok := resp["Data"].(map[string]any); ok {
			addFrom(inner)
		}
	}
	return lists
}

func firstWorkBuddyCapacity(values ...any) (float64, bool) {
	for _, v := range values {
		if f, ok := parseWorkBuddyCapacity(v); ok {
			return f, true
		}
	}
	return 0, false
}

func parseWorkBuddyCapacity(v any) (float64, bool) {
	if f, ok := parseAnyFloat(v); ok {
		return f, true
	}
	if m, ok := v.(map[string]any); ok {
		for _, k := range []string{"Precise", "precise", "Value", "value"} {
			if f, ok := parseAnyFloat(m[k]); ok {
				return f, true
			}
		}
	}
	return 0, false
}

func workBuddyPackageLabel(pkg map[string]any, idx int) string {
	for _, key := range []string{"PackageName", "PackageCode", "ProductCode", "CapacityType"} {
		if s, ok := pkg[key].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return fmt.Sprintf("Pack %d", idx+1)
}
