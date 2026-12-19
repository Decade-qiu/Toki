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
	"strconv"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/domain"
	"github.com/decade-app/decade/internal/security"
)

const (
	TraeProviderID            = "trae"
	traeCNHost                = "api.trae.cn"
	traeIntlSGHost            = "api-sg-central.trae.ai"
	traeIntlUSHost            = "api-us-east.trae.ai"
	traeEnterpriseHost        = "console.enterprise.trae.cn"
	traeEntUsagePath          = "/trae/api/v2/pay/ide_user_ent_usage"
	traeCNEntUsageURL         = "https://api.trae.cn/trae/api/v2/pay/ide_user_ent_usage"
	traeIntlEntUsageURL       = "https://api-sg-central.trae.ai/trae/api/v2/pay/ide_user_ent_usage"
	traeIntlUSEntUsageURL     = "https://api-us-east.trae.ai/trae/api/v2/pay/ide_user_ent_usage"
	traeEnterpriseQuotaURL    = "https://console.enterprise.trae.cn/trae/gtm/tob/api/v1/config/get_personal_quota"
	traeEnterpriseUsageURL    = "https://console.enterprise.trae.cn/trae/gtm/tob/api/v1/config/get_user_model_usage"
	traeEnterpriseCoreDataURL = "https://console.enterprise.trae.cn/trae/gtm/tob/api/v1/config/get_personal_core_data"
)

var traeEntUsagePayload = []byte(`{"require_usage":true,"req_source":2}`)

type Trae struct {
	client *http.Client
	creds  *CredentialStore
}

func NewTrae(creds ...*CredentialStore) (*Trae, error) {
	client, err := security.NewAllowlistClient(8*time.Second, traeCNHost, traeIntlSGHost, traeIntlUSHost, traeEnterpriseHost)
	if err != nil {
		return nil, err
	}
	var store *CredentialStore
	if len(creds) > 0 {
		store = creds[0]
	}
	return &Trae{client: client, creds: store}, nil
}

func (t *Trae) ID() string { return TraeProviderID }

type traeAuthResolved struct {
	token    string
	region   string
	host     string
	deviceID string
	source   string
}

func (t *Trae) Fetch(ctx context.Context, now time.Time) (domain.QuotaCard, error) {
	card := domain.QuotaCard{
		Provider:    TraeProviderID,
		DisplayName: "Trae",
		Status:      domain.QuotaStatusNotConfigured,
		Beta:        true,
		Detail:      "Sign in to Trae IDE or add a Cloud-IDE-JWT token in Settings.",
		Quotas:      []domain.QuotaWindow{},
	}

	cred := t.creds.Get(TraeProviderID)
	resolved := resolveTraeAuth(cred)
	if resolved.token == "" && cred.HeaderValue("Authorization") == "" && cred.HeaderValue("X-Cloudide-Token") == "" {
		if resolved.source == "trae-desktop-encrypted" {
			card.Source = resolved.source
			card.Detail = "Trae Desktop token is encrypted (tc format); paste Cloud-IDE-JWT token in Settings."
		}
		return card, nil
	}

	region := strings.ToLower(strings.TrimSpace(cred.Region))
	if region == "" {
		region = resolved.region
	}
	if region == "" {
		region = "cn"
	}

	if region == "enterprise" || region == "tob" {
		return t.fetchEnterprise(ctx, now, resolved, cred, card)
	}

	type endpointSpec struct {
		url  string
		host string
	}
	var endpoints []endpointSpec
	seenHost := map[string]bool{}
	addEndpoint := func(host string) {
		if seenHost[host] {
			return
		}
		switch host {
		case traeCNHost:
			endpoints = append(endpoints, endpointSpec{traeCNEntUsageURL, traeCNHost})
			seenHost[host] = true
		case traeIntlSGHost:
			endpoints = append(endpoints, endpointSpec{traeIntlEntUsageURL, traeIntlSGHost})
			seenHost[host] = true
		case traeIntlUSHost:
			endpoints = append(endpoints, endpointSpec{traeIntlUSEntUsageURL, traeIntlUSHost})
			seenHost[host] = true
		}
	}

	// Only prioritize the locally detected host if the user did not override the region explicitly.
	if strings.TrimSpace(cred.Region) == "" && resolved.host != "" {
		addEndpoint(resolved.host)
	}
	switch region {
	case "intl", "global":
		addEndpoint(traeIntlSGHost)
		addEndpoint(traeIntlUSHost)
		addEndpoint(traeCNHost)
	default:
		addEndpoint(traeCNHost)
		addEndpoint(traeIntlSGHost)
		addEndpoint(traeIntlUSHost)
	}

	var (
		lastErr      error
		emptySuccess *domain.QuotaCard
	)
	for _, ep := range endpoints {
		body, err := t.postJSON(ctx, ep.url, traeEntUsagePayload, resolved.token, resolved.deviceID, cred.Headers)
		if err != nil {
			lastErr = err
			continue
		}
		if apiErr := checkTraeAPICode(body); apiErr != nil {
			lastErr = apiErr
			continue
		}
		plan, windows := parseTraeQuotaResponse(body, false)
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
		candidate.Detail = ""
		if len(windows) > 0 {
			return candidate, nil
		}
		candidate.Detail = "Connected to Trae, but no metered quota packs were found in the response."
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
	card.Detail = "Could not refresh Trae quota; check token and region in Settings."
	return card, lastErr
}

func (t *Trae) fetchEnterprise(ctx context.Context, now time.Time, resolved traeAuthResolved, cred ProviderCredential, card domain.QuotaCard) (domain.QuotaCard, error) {
	quotaBody, err := t.postJSON(ctx, traeEnterpriseQuotaURL, []byte(`{}`), resolved.token, resolved.deviceID, cred.Headers)
	if err != nil {
		card.Status = domain.QuotaStatusError
		card.Source = resolved.source
		card.Detail = "Could not refresh Trae Enterprise quota; check token in Settings."
		return card, err
	}
	if apiErr := checkTraeAPICode(quotaBody); apiErr != nil {
		card.Status = domain.QuotaStatusError
		card.Source = resolved.source
		card.Detail = "Could not refresh Trae Enterprise quota; check token in Settings."
		return card, apiErr
	}

	// Enterprise get_personal_quota only returns quota limits; actual spend lives in get_user_model_usage,
	// and billing cycle reset time lives in get_personal_core_data (both best-effort).
	var usageBody, coreBody []byte
	if body, uErr := t.postJSON(ctx, traeEnterpriseUsageURL, []byte(`{}`), resolved.token, resolved.deviceID, cred.Headers); uErr == nil && checkTraeAPICode(body) == nil {
		usageBody = body
	}
	if body, cErr := t.postJSON(ctx, traeEnterpriseCoreDataURL, []byte(`{}`), resolved.token, resolved.deviceID, cred.Headers); cErr == nil && checkTraeAPICode(body) == nil {
		coreBody = body
	}

	plan, windows := parseTraeEnterpriseResponses(quotaBody, usageBody, coreBody)
	fetchedAt := now.UTC()
	expiresAt := fetchedAt.Add(5 * time.Minute)
	card.Status = domain.QuotaStatusAvailable
	card.Source = traeEnterpriseHost
	card.SourceState = PlanSourceStateConfirmed
	card.Plan = plan
	card.FetchedAt = &fetchedAt
	card.ExpiresAt = &expiresAt
	card.Quotas = windows
	card.Detail = ""
	if len(windows) == 0 {
		card.Detail = "Connected to Trae Enterprise, but no metered quota pools were found in the response."
	}
	return card, nil
}

func resolveTraeToken(cred ProviderCredential) (token, region, source string) {
	r := resolveTraeAuth(cred)
	return r.token, r.region, r.source
}

func resolveTraeAuth(cred ProviderCredential) traeAuthResolved {
	if manual := cred.Secret(); manual != "" {
		return traeAuthResolved{token: stripCloudIDEPrefix(manual), source: "manual"}
	}
	sawEncrypted := false
	if home, err := os.UserHomeDir(); err == nil {
		for _, cand := range traeStorageCandidates(home) {
			tok, host, deviceID, encrypted := readTraeStorageAuth(cand.path)
			if encrypted {
				sawEncrypted = true
				continue
			}
			if tok != "" {
				region := cand.region
				if host == traeCNHost {
					region = "cn"
				} else if host == traeIntlSGHost || host == traeIntlUSHost {
					region = "intl"
				} else if host == traeEnterpriseHost {
					region = "enterprise"
				}
				return traeAuthResolved{
					token:    stripCloudIDEPrefix(tok),
					region:   region,
					host:     host,
					deviceID: deviceID,
					source:   "trae-desktop",
				}
			}
		}
	}
	if sawEncrypted {
		return traeAuthResolved{source: "trae-desktop-encrypted"}
	}
	return traeAuthResolved{}
}

func stripCloudIDEPrefix(token string) string {
	token = strings.TrimSpace(token)
	if len(token) > len("Cloud-IDE-JWT ") && strings.EqualFold(token[:len("Cloud-IDE-JWT ")], "Cloud-IDE-JWT ") {
		return strings.TrimSpace(token[len("Cloud-IDE-JWT "):])
	}
	return token
}

type traeStorageCandidate struct {
	path   string
	region string
}

func traeStorageCandidates(home string) []traeStorageCandidate {
	switch runtime.GOOS {
	case "darwin":
		return []traeStorageCandidate{
			{filepath.Join(home, "Library", "Application Support", "Trae CN", "User", "globalStorage", "storage.json"), "cn"},
			{filepath.Join(home, "Library", "Application Support", "Trae", "User", "globalStorage", "storage.json"), "intl"},
		}
	case "linux":
		return []traeStorageCandidate{
			{filepath.Join(home, ".config", "Trae CN", "User", "globalStorage", "storage.json"), "cn"},
			{filepath.Join(home, ".config", "Trae", "User", "globalStorage", "storage.json"), "intl"},
		}
	default:
		return nil
	}
}

func readTraeStorageToken(path string) string {
	tok, _ := readTraeStorageTokenState(path)
	return tok
}

func readTraeStorageTokenState(path string) (token string, encrypted bool) {
	tok, _, _, enc := readTraeStorageAuth(path)
	return tok, enc
}

func readTraeStorageAuth(path string) (token, host, deviceID string, encrypted bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", "", false
	}
	var raw map[string]any
	if json.Unmarshal(data, &raw) != nil {
		return "", "", "", false
	}
	for k, v := range raw {
		if !strings.Contains(strings.ToLower(k), "icubeauthinfo") {
			continue
		}
		if s, ok := v.(string); ok {
			trimmed := strings.TrimSpace(s)
			// Trae CN / newer builds store base64 blobs prefixed with magic header `tc\x05\x10\x00\x00` ("dGMF...").
			if strings.HasPrefix(trimmed, "dGMF") {
				encrypted = true
				continue
			}
		}
		if tok := extractNestedToken(v); tok != "" {
			rawHost := extractNestedString(v, "host", "apiHost", "api_host", "baseUrl", "base_url", "domain")
			devID := extractNestedString(v, "deviceId", "device_id", "x-device-id")
			return tok, normalizeTraeAllowlistedHost(rawHost), devID, false
		}
	}
	return "", "", "", encrypted
}

func normalizeTraeAllowlistedHost(raw string) string {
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
	case traeCNHost, traeIntlSGHost, traeIntlUSHost, traeEnterpriseHost:
		return host
	default:
		return ""
	}
}

func extractNestedString(value any, keys ...string) string {
	switch typed := value.(type) {
	case string:
		trimmed := strings.TrimSpace(typed)
		if strings.HasPrefix(trimmed, "{") {
			var obj map[string]any
			if json.Unmarshal([]byte(trimmed), &obj) == nil {
				return extractNestedString(obj, keys...)
			}
		}
		return ""
	case map[string]any:
		for _, key := range keys {
			if s, ok := typed[key].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
		for _, sub := range typed {
			if found := extractNestedString(sub, keys...); found != "" {
				return found
			}
		}
	}
	return ""
}

func extractNestedToken(value any) string {
	return extractNestedString(value, "token", "accessToken", "access_token", "jwt", "cloudide_token")
}

func (t *Trae) postJSON(ctx context.Context, endpoint string, payload []byte, token, deviceID string, customHeaders map[string]string) ([]byte, error) {
	if len(payload) == 0 {
		payload = []byte(`{}`)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Decade/0.1")
	if token != "" {
		req.Header.Set("Authorization", "Cloud-IDE-JWT "+token)
		req.Header.Set("X-Cloudide-Token", token)
	}
	if deviceID != "" {
		req.Header.Set("x-device-id", deviceID)
	}
	applyCustomHeaders(req, customHeaders)
	resp, err := t.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errors.New("Trae authentication expired")
	case http.StatusTooManyRequests:
		return nil, errors.New("Trae API rate limited")
	default:
		return nil, fmt.Errorf("Trae API returned HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 256<<10))
}

func checkTraeAPICode(body []byte) error {
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return fmt.Errorf("decode Trae response: %w", err)
	}
	if codeVal, ok := parseAnyFloat(raw["code"]); ok {
		code := int(codeVal)
		if code != 0 && code != 200 {
			return fmt.Errorf("Trae API returned code %d", code)
		}
	}
	return nil
}

func parseTraeQuotaResponse(body []byte, enterprise bool) (string, []domain.QuotaWindow) {
	if enterprise {
		return parseTraeEnterpriseResponses(body, nil, nil)
	}
	var raw map[string]any
	if json.Unmarshal(body, &raw) != nil {
		return "", []domain.QuotaWindow{}
	}
	if data, ok := raw["data"].(map[string]any); ok {
		raw = data
	}
	if inner, ok := raw["user_ent_usage"].(map[string]any); ok {
		raw = inner
	}
	return parseTraeEntitlementPacks(raw)
}

func parseTraeEnterpriseResponses(quotaBody, usageBody, coreBody []byte) (string, []domain.QuotaWindow) {
	var raw map[string]any
	if json.Unmarshal(quotaBody, &raw) != nil {
		return "enterprise", []domain.QuotaWindow{}
	}
	if data, ok := raw["data"].(map[string]any); ok {
		raw = data
	}
	q, ok := raw["user_model_quota"].(map[string]any)
	if !ok {
		return "enterprise", []domain.QuotaWindow{}
	}

	seatCostUsed, hasSeatCost, extraCostUsed, hasExtraCost, totalTokensUsed, hasTotalTokens := parseTraeEnterpriseUsage(usageBody)
	reset := parseTraeEnterpriseReset(coreBody)

	windows := []domain.QuotaWindow{}
	addPair := func(key, label, totalKey, usedKey, remainKey string, extUsed float64, hasExtUsed bool) {
		total, okT := parseAnyFloat(q[totalKey])
		if !okT || total <= 0 {
			return
		}
		var used float64
		switch {
		case hasExtUsed:
			used = extUsed
		default:
			if u, okU := parseAnyFloat(q[usedKey]); okU {
				used = u
			} else if r, okR := parseAnyFloat(q[remainKey]); okR {
				used = total - r
			}
		}
		usedPct := clampPercent((used / total) * 100)
		windows = append(windows, domain.QuotaWindow{
			Key:              key,
			Label:            label,
			UsedPercent:      usedPct,
			RemainingPercent: 100 - usedPct,
			ResetsAt:         reset,
		})
	}
	addPair("seat_currency", "Seat", "seat_pool_currency_quota", "seat_pool_currency_used", "seat_pool_currency_remaining", seatCostUsed, hasSeatCost)
	addPair("paygo_currency", "Paygo", "paygo_currency_quota", "paygo_currency_used", "paygo_currency_remaining", extraCostUsed, hasExtraCost)
	addPair("seat_tokens", "Tokens", "seat_pool_token_quota", "seat_pool_token_used", "seat_pool_token_remaining", totalTokensUsed, hasTotalTokens)
	return "enterprise", windows
}

func parseTraeEnterpriseUsage(body []byte) (seatCost float64, hasSeat bool, extraCost float64, hasExtra bool, totalTokens float64, hasTokens bool) {
	if len(body) == 0 {
		return
	}
	var raw map[string]any
	if json.Unmarshal(body, &raw) != nil {
		return
	}
	if data, ok := raw["data"].(map[string]any); ok {
		raw = data
	}
	if v, ok := parseAnyFloat(raw["seat_total_cost_currency"]); ok {
		seatCost, hasSeat = v, true
	}
	if v, ok := parseAnyFloat(raw["extra_total_cost_currency"]); ok {
		extraCost, hasExtra = v, true
	}

	var summedCost, summedTokens float64
	var sawCost, sawTokens bool
	if users, ok := raw["user_usage_list"].([]any); ok {
		for _, item := range users {
			userMap, ok := item.(map[string]any)
			if !ok {
				continue
			}
			inSeat, _ := userMap["in_seat_detail"].(map[string]any)
			details, _ := inSeat["chat_usage_details"].([]any)
			for _, d := range details {
				detail, ok := d.(map[string]any)
				if !ok {
					continue
				}
				if c, ok := parseAnyFloat(detail["total_cost_currency"]); ok {
					summedCost += c
					sawCost = true
				}
				if tok, ok := parseAnyFloat(detail["total_token_usage"]); ok {
					summedTokens += tok
					sawTokens = true
				}
			}
		}
	}
	if !hasSeat && sawCost {
		seatCost, hasSeat = summedCost, true
	}
	if sawTokens {
		totalTokens, hasTokens = summedTokens, true
	}
	return
}

func parseTraeEnterpriseReset(body []byte) *time.Time {
	if len(body) == 0 {
		return nil
	}
	var raw map[string]any
	if json.Unmarshal(body, &raw) != nil {
		return nil
	}
	if data, ok := raw["data"].(map[string]any); ok {
		raw = data
	}
	for _, key := range []string{"reset_time", "ResetTime", "next_reset_time", "billing_cycle_end"} {
		if ts := parseAnyTime(raw[key]); ts != nil {
			return ts
		}
	}
	return nil
}

func parseTraeEntitlementPacks(raw map[string]any) (string, []domain.QuotaWindow) {
	packs, _ := raw["user_entitlement_pack_list"].([]any)
	plan := ""
	windows := []domain.QuotaWindow{}
	for idx, item := range packs {
		pack, ok := item.(map[string]any)
		if !ok {
			continue
		}
		base, _ := pack["entitlement_base_info"].(map[string]any)
		usage, _ := pack["usage"].(map[string]any)

		if isTraePackInactive(pack, base) {
			continue
		}

		packName := traePackLabel(pack, base, idx)
		if plan == "" {
			if p, ok := base["product_name"].(string); ok && strings.TrimSpace(p) != "" {
				plan = strings.TrimSpace(p)
			} else if p, ok := base["name"].(string); ok && strings.TrimSpace(p) != "" {
				plan = strings.TrimSpace(p)
			} else if p := traeProductTypeName(base["product_type"]); p != "" {
				plan = p
			}
		}

		limit, used, okQuota := extractTraePackQuota(pack, base, usage)
		if !okQuota || limit <= 0 {
			continue
		}

		var reset *time.Time
		for _, candidate := range []any{base["end_time"], base["expire_time"], pack["expire_time"], pack["end_time"]} {
			if ts := parseAnyTime(candidate); ts != nil {
				reset = ts
				break
			}
		}

		usedPct := clampPercent((used / limit) * 100)
		windows = append(windows, domain.QuotaWindow{
			Key:              fmt.Sprintf("pack_%d", idx),
			Label:            packName,
			UsedPercent:      usedPct,
			RemainingPercent: 100 - usedPct,
			ResetsAt:         reset,
		})
	}
	return plan, windows
}

func isTraePackInactive(pack, base map[string]any) bool {
	for _, m := range []map[string]any{pack, base} {
		if s, ok := m["status"].(string); ok {
			switch strings.ToLower(strings.TrimSpace(s)) {
			case "expired", "inactive", "cancelled", "canceled", "disabled":
				return true
			}
		}
	}
	return false
}

func traePackLabel(pack, base map[string]any, idx int) string {
	for _, candidate := range []any{base["product_name"], base["name"], pack["display_desc"]} {
		if s, ok := candidate.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	if p := traeProductTypeName(base["product_type"]); p != "" {
		return p
	}
	return fmt.Sprintf("Pack %d", idx+1)
}

func traeProductTypeName(v any) string {
	if s, ok := v.(string); ok {
		s = strings.TrimSpace(s)
		if s == "" {
			return ""
		}
		if n, err := strconv.Atoi(s); err == nil {
			return traeProductTypeLabel(n)
		}
		return s
	}
	if f, ok := parseAnyFloat(v); ok {
		return traeProductTypeLabel(int(f))
	}
	return ""
}

func traeProductTypeLabel(code int) string {
	switch code {
	case 0:
		return "Free"
	case 1:
		return "Pro"
	case 2:
		return "Pro+"
	case 3:
		return "Ultra"
	case 4:
		return "Extra"
	default:
		return fmt.Sprintf("Plan %d", code)
	}
}

func extractTraePackQuota(pack, base, usage map[string]any) (limit, used float64, ok bool) {
	baseQuota, _ := base["quota"].(map[string]any)
	packQuota, _ := pack["quota"].(map[string]any)

	// 1. Credits-based entitlement packs (Trae CN / check-in / credit subscriptions).
	if l, okL := firstPositiveFloat(baseQuota["credits_limit"], packQuota["credits_limit"], pack["credits_limit"]); okL {
		if u, okU := firstAnyFloat(usage["credits_used"], usage["credits_amount"], usage["used"]); okU {
			return l, u, true
		}
		return l, 0, true
	}

	// 2. Basic / bonus usage packs (Trae CN / Global dollar or request tiers).
	basicLimit, hasBasic := firstPositiveFloat(baseQuota["basic_usage_limit"], packQuota["basic_usage_limit"])
	bonusLimit, hasBonus := firstPositiveFloat(baseQuota["bonus_usage_limit"], packQuota["bonus_usage_limit"])
	if hasBasic || hasBonus {
		var totalLimit, totalUsed float64
		if hasBasic {
			totalLimit += basicLimit
			if u, okU := firstAnyFloat(usage["basic_usage_amount"], usage["basic_usage_used"]); okU {
				totalUsed += u
			}
		}
		if hasBonus {
			totalLimit += bonusLimit
			if u, okU := firstAnyFloat(usage["bonus_usage_amount"], usage["bonus_usage_used"]); okU {
				totalUsed += u
			}
		}
		if totalLimit > 0 {
			return totalLimit, totalUsed, true
		}
	}

	// 3. Fast request packs (premium_model_fast_amount).
	if l, okL := firstPositiveFloat(baseQuota["premium_model_fast_amount"], packQuota["premium_model_fast_amount"]); okL {
		if u, okU := firstAnyFloat(usage["premium_model_fast_amount"]); okU {
			return l, u, true
		}
		return l, 0, true
	}

	// 4. Generic quota object shape (`pack.quota.{total, used, remaining}` / `usage.dollar_usage`).
	if l, okL := firstPositiveFloat(packQuota["total"], baseQuota["total"]); okL {
		if u, okU := firstAnyFloat(packQuota["used"], usage["dollar_usage"], usage["used"]); okU {
			return l, u, true
		}
		if rem, okR := firstAnyFloat(packQuota["remaining"], baseQuota["remaining"]); okR {
			return l, l - rem, true
		}
		return l, 0, true
	}

	return 0, 0, false
}

func firstPositiveFloat(values ...any) (float64, bool) {
	for _, v := range values {
		if f, ok := parseAnyFloat(v); ok && f > 0 {
			return f, true
		}
	}
	return 0, false
}

func firstAnyFloat(values ...any) (float64, bool) {
	for _, v := range values {
		if f, ok := parseAnyFloat(v); ok {
			return f, true
		}
	}
	return 0, false
}

func parseAnyTime(v any) *time.Time {
	switch val := v.(type) {
	case string:
		trimmed := strings.TrimSpace(val)
		if trimmed == "" {
			return nil
		}
		if ts := parseFlexibleTime(trimmed); ts != nil {
			return ts
		}
		if n, err := strconv.ParseInt(trimmed, 10, 64); err == nil && n > 0 {
			return unixAutoReset(n)
		}
		return nil
	default:
		if f, ok := parseAnyFloat(v); ok && f > 0 {
			return unixAutoReset(int64(f))
		}
		return nil
	}
}

func parseAnyFloat(v any) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case int64:
		return float64(val), true
	case int:
		return float64(val), true
	case json.Number:
		f, err := val.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		return f, err == nil
	default:
		return 0, false
	}
}
