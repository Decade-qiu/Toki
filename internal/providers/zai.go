package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/domain"
	"github.com/decade-app/decade/internal/security"
)

const (
	ZAIProviderID     = "zai"
	zaiGlobalQuotaURL = "https://api.z.ai/api/monitor/usage/quota/limit"
	zaiChinaQuotaURL  = "https://open.bigmodel.cn/api/monitor/usage/quota/limit"
)

type ZAI struct {
	client *http.Client
	creds  *CredentialStore
}

func NewZAI(creds ...*CredentialStore) (*ZAI, error) {
	client, err := security.NewAllowlistClient(8*time.Second, "api.z.ai", "open.bigmodel.cn")
	if err != nil {
		return nil, err
	}
	var store *CredentialStore
	if len(creds) > 0 {
		store = creds[0]
	}
	return &ZAI{client: client, creds: store}, nil
}

func (z *ZAI) ID() string { return ZAIProviderID }

type zaiQuotaLimit struct {
	Type          string   `json:"type"`
	Unit          int      `json:"unit"`
	Number        float64  `json:"number"`
	Usage         float64  `json:"usage"`
	CurrentValue  float64  `json:"currentValue"`
	Remaining     *float64 `json:"remaining"`
	Percentage    *float64 `json:"percentage"`
	NextResetTime int64    `json:"nextResetTime"`
}

type zaiQuotaResponse struct {
	Code    int    `json:"code"`
	Msg     string `json:"msg"`
	Success *bool  `json:"success"`
	Data    struct {
		Level  string          `json:"level"`
		Limits []zaiQuotaLimit `json:"limits"`
	} `json:"data"`
}

func (z *ZAI) Fetch(ctx context.Context, now time.Time) (domain.QuotaCard, error) {
	card := domain.QuotaCard{
		Provider:    ZAIProviderID,
		DisplayName: "Z.ai",
		Status:      domain.QuotaStatusNotConfigured,
		Detail:      "Add a Z.ai / BigModel Coding Plan API key in Settings.",
		Quotas:      []domain.QuotaWindow{},
	}
	cred := z.creds.Get(ZAIProviderID)
	apiKey := cred.Secret()
	source := "manual"
	envRegion := ""
	if apiKey == "" {
		for _, item := range []struct {
			name   string
			region string
		}{
			{"ZAI_API_KEY", "global"},
			{"ZHIPU_API_KEY", "cn"},
			{"BIGMODEL_API_KEY", "cn"},
		} {
			if v := strings.TrimSpace(os.Getenv(item.name)); v != "" {
				apiKey = v
				source = "env"
				envRegion = item.region
				break
			}
		}
	}
	if apiKey == "" && cred.HeaderValue("Authorization") == "" {
		return card, nil
	}
	if strings.TrimSpace(cred.Region) == "" && envRegion != "" {
		cred.Region = envRegion
	}

	endpoint, host := zaiEndpoint(cred)
	resp, err := z.fetch(ctx, endpoint, apiKey, cred)
	if err != nil {
		card.Status = domain.QuotaStatusError
		card.Source = source
		card.Detail = sanitizeZAIErr(err)
		return card, err
	}

	fetchedAt := now.UTC()
	expiresAt := fetchedAt.Add(5 * time.Minute)
	card.Status = domain.QuotaStatusAvailable
	card.Source = host
	card.SourceState = PlanSourceStateConfirmed
	card.Plan = strings.TrimSpace(resp.Data.Level)
	card.FetchedAt = &fetchedAt
	card.ExpiresAt = &expiresAt
	card.Quotas = zaiQuotaWindows(resp)
	card.Detail = ""
	if len(card.Quotas) == 0 {
		card.Detail = "Connected, but no quota windows were reported."
	}
	return card, nil
}

func zaiEndpoint(cred ProviderCredential) (endpoint, host string) {
	region := strings.ToLower(strings.TrimSpace(cred.Region))
	if region == "cn" || region == "china" || region == "bigmodel" {
		endpoint = zaiChinaQuotaURL
		host = "open.bigmodel.cn"
		if strings.TrimSpace(cred.Organization) != "" || strings.TrimSpace(cred.Project) != "" {
			endpoint += "?type=2"
		}
		return endpoint, host
	}
	return zaiGlobalQuotaURL, "api.z.ai"
}

func (z *ZAI) fetch(ctx context.Context, endpoint, apiKey string, cred ProviderCredential) (*zaiQuotaResponse, error) {
	// BigModel/Z.ai endpoints accept raw key or Bearer depending on gateway version.
	authValues := []string{apiKey, "Bearer " + apiKey}
	if apiKey == "" || cred.HeaderValue("Authorization") != "" {
		authValues = []string{""}
	}
	var lastErr error
	for _, auth := range authValues {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Accept-Language", "en-US,en")
		req.Header.Set("User-Agent", "Decade/0.1")
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		if org := strings.TrimSpace(cred.Organization); org != "" {
			req.Header.Set("bigmodel-organization", org)
		}
		if proj := strings.TrimSpace(cred.Project); proj != "" {
			req.Header.Set("bigmodel-project", proj)
		}
		applyCustomHeaders(req, cred.Headers)
		resp, err := z.client.Do(req)
		if err != nil {
			return nil, err
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode == http.StatusOK {
			var out zaiQuotaResponse
			if err := json.Unmarshal(body, &out); err != nil {
				return nil, fmt.Errorf("decode Z.ai quota response: %w", err)
			}
			if apiErr, retryAuth := checkZAIResponseStatus(&out); apiErr != nil {
				lastErr = apiErr
				if retryAuth {
					continue
				}
				return nil, apiErr
			}
			return &out, nil
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			return nil, errors.New("z.ai quota API is rate limited")
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			lastErr = errors.New("z.ai API key rejected")
			continue
		}
		return nil, fmt.Errorf("z.ai quota API returned HTTP %d", resp.StatusCode)
	}
	return nil, lastErr
}

func checkZAIResponseStatus(out *zaiQuotaResponse) (err error, retryAuth bool) {
	if out == nil {
		return errors.New("empty z.ai response"), false
	}
	if out.Success != nil && !*out.Success {
		if isZAIAuthErrorCode(out.Code, out.Msg) {
			return errors.New("z.ai API key rejected"), true
		}
		if out.Code != 0 {
			return fmt.Errorf("z.ai quota API returned code %d", out.Code), false
		}
		return errors.New("z.ai quota API returned unsuccessful response"), false
	}
	if out.Code != 0 && out.Code != 200 {
		if isZAIAuthErrorCode(out.Code, out.Msg) {
			return errors.New("z.ai API key rejected"), true
		}
		return fmt.Errorf("z.ai quota API returned code %d", out.Code), false
	}
	return nil, false
}

func isZAIAuthErrorCode(code int, msg string) bool {
	if code == http.StatusUnauthorized || code == http.StatusForbidden || (code >= 1000 && code <= 1004) {
		return true
	}
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "token") || strings.Contains(lower, "auth") || strings.Contains(lower, "apikey") || strings.Contains(lower, "api key")
}

func zaiQuotaWindows(resp *zaiQuotaResponse) []domain.QuotaWindow {
	if resp == nil {
		return []domain.QuotaWindow{}
	}
	windows := []domain.QuotaWindow{}
	seenKey := map[string]bool{}
	for idx, lim := range resp.Data.Limits {
		key, label := zaiLimitKeyLabel(lim, idx)
		if seenKey[key] {
			key = fmt.Sprintf("%s_%d", key, idx)
		}
		seenKey[key] = true
		used := clampPercent(zaiLimitUsedPercent(lim))
		windows = append(windows, domain.QuotaWindow{
			Key:              key,
			Label:            label,
			UsedPercent:      used,
			RemainingPercent: 100 - used,
			ResetsAt:         unixAutoReset(lim.NextResetTime),
		})
	}
	return windows
}

func zaiLimitKeyLabel(lim zaiQuotaLimit, idx int) (string, string) {
	num := int(lim.Number)
	switch lim.Type {
	case "TOKENS_LIMIT", "CREDIT_LIMIT":
		switch lim.Unit {
		case 3:
			if num == 5 || num <= 0 {
				return "five_hour", "5 hours"
			}
			return fmt.Sprintf("hours_%d", num), fmt.Sprintf("%dh", num)
		case 4:
			if num <= 0 {
				num = 1
			}
			return fmt.Sprintf("days_%d", num), fmt.Sprintf("%dd", num)
		case 5:
			return "monthly", "Monthly"
		case 6:
			if num == 1 || num <= 0 {
				return "seven_day", "7 days"
			}
			return fmt.Sprintf("weeks_%d", num), fmt.Sprintf("%dw", num)
		default:
			if lim.Type == "CREDIT_LIMIT" {
				return fmt.Sprintf("credits_%d", lim.Unit), "Credits"
			}
			return fmt.Sprintf("tokens_%d", lim.Unit), "Tokens"
		}
	case "TIME_LIMIT":
		if lim.Unit == 5 {
			return "monthly_tools", "Tools"
		}
		return fmt.Sprintf("time_%d", lim.Unit), "Tools"
	default:
		label := strings.TrimSpace(lim.Type)
		if label == "" {
			label = fmt.Sprintf("Limit %d", idx+1)
		}
		return fmt.Sprintf("limit_%d", idx), label
	}
}

func zaiLimitUsedPercent(lim zaiQuotaLimit) float64 {
	if lim.Percentage != nil && (*lim.Percentage > 0 || lim.CurrentValue <= 0) {
		return *lim.Percentage
	}
	if lim.Usage > 0 {
		if lim.CurrentValue > 0 {
			return (lim.CurrentValue / lim.Usage) * 100
		}
		if lim.Remaining != nil {
			return ((lim.Usage - *lim.Remaining) / lim.Usage) * 100
		}
	}
	if lim.Percentage != nil {
		return *lim.Percentage
	}
	return 0
}

func sanitizeZAIErr(err error) string {
	if err == nil {
		return ""
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "rejected") {
		return "Z.ai API key rejected; check the key and region in Settings."
	}
	if strings.Contains(lower, "rate limit") {
		return "Z.ai quota API is rate limited."
	}
	return "Could not refresh Z.ai quota."
}
