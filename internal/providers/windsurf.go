package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

const (
	WindsurfProviderID         = "windsurf"
	windsurfLanguageServerPath = "/exa.language_server_pb.LanguageServerService/GetUserStatus"
	windsurfSeatManagementPath = "/exa.seat_management_pb.SeatManagementService/GetUserStatus"
)

type Windsurf struct {
	client *http.Client
	creds  *CredentialStore
}

func NewWindsurf(creds ...*CredentialStore) *Windsurf {
	var store *CredentialStore
	if len(creds) > 0 {
		store = creds[0]
	}
	return &Windsurf{
		client: newLoopbackHTTPClient(4 * time.Second),
		creds:  store,
	}
}

func (w *Windsurf) ID() string { return WindsurfProviderID }

type windsurfUserStatusResponse struct {
	UserStatus *struct {
		Email      string `json:"email"`
		PlanStatus *struct {
			PlanStart              string   `json:"planStart"`
			PlanEnd                string   `json:"planEnd"`
			AvailablePromptCredits *float64 `json:"availablePromptCredits"`
			UsedPromptCredits      *float64 `json:"usedPromptCredits"`
			AvailableFlowCredits   *float64 `json:"availableFlowCredits"`
			UsedFlowCredits        *float64 `json:"usedFlowCredits"`
			AvailableFlexCredits   *float64 `json:"availableFlexCredits"`
			UsedFlexCredits        *float64 `json:"usedFlexCredits"`
			PlanInfo               *struct {
				PlanName             string   `json:"planName"`
				MonthlyPromptCredits *float64 `json:"monthlyPromptCredits"`
				MonthlyFlowCredits   *float64 `json:"monthlyFlowCredits"`
			} `json:"planInfo"`
		} `json:"planStatus"`
	} `json:"userStatus"`
}

func (w *Windsurf) Fetch(ctx context.Context, now time.Time) (domain.QuotaCard, error) {
	card := domain.QuotaCard{
		Provider:    WindsurfProviderID,
		DisplayName: "Windsurf",
		Status:      domain.QuotaStatusNotRunning,
		Beta:        true,
		Detail:      "Open Windsurf (or set a loopback URL and CSRF token in Settings) to track quota.",
		Quotas:      []domain.QuotaWindow{},
	}

	cred := w.creds.Get(WindsurfProviderID)
	endpoints, source, err := resolveWindsurfTargets(ctx, cred)
	if err != nil {
		card.Status = domain.QuotaStatusError
		card.Detail = "Invalid Windsurf loopback base URL in Settings."
		return card, err
	}
	if len(endpoints) == 0 {
		return card, nil
	}

	apiKey := resolveWindsurfAPIKey(cred)
	var lastErr error
	for _, target := range endpoints {
		resp, err := w.fetch(ctx, target.baseURL, target.csrfToken, apiKey, cred.Headers)
		if err != nil {
			lastErr = err
			continue
		}
		fetchedAt := now.UTC()
		expiresAt := fetchedAt.Add(5 * time.Minute)
		card.Status = domain.QuotaStatusAvailable
		card.Source = source
		card.SourceState = PlanSourceStateConfirmed
		card.FetchedAt = &fetchedAt
		card.ExpiresAt = &expiresAt
		card.Detail = ""
		if resp.UserStatus != nil {
			card.Account = redactAccountForDisplay(resp.UserStatus.Email)
			if resp.UserStatus.PlanStatus != nil && resp.UserStatus.PlanStatus.PlanInfo != nil {
				card.Plan = strings.TrimSpace(resp.UserStatus.PlanStatus.PlanInfo.PlanName)
			}
		}
		card.Quotas = windsurfQuotaWindows(resp)
		if len(card.Quotas) == 0 {
			card.Detail = "Windsurf responded, but no prompt/flow/flex credit windows were reported."
		}
		return card, nil
	}
	if lastErr != nil {
		card.Status = domain.QuotaStatusError
		card.Source = source
		card.Detail = "Could not reach Windsurf local language server."
		return card, lastErr
	}
	return card, nil
}

func resolveWindsurfAPIKey(cred ProviderCredential) string {
	if manual := cred.Secret(); manual != "" {
		return manual
	}
	if home, err := os.UserHomeDir(); err == nil {
		return readWindsurfDesktopAPIKey(home)
	}
	return ""
}

func parseWindsurfAuthStatusAPIKey(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "{") {
		return ""
	}
	var payload struct {
		APIKey string `json:"apiKey"`
	}
	if json.Unmarshal([]byte(raw), &payload) != nil {
		return ""
	}
	return strings.TrimSpace(payload.APIKey)
}

type windsurfTarget struct {
	baseURL   string
	csrfToken string
}

func resolveWindsurfTargets(ctx context.Context, cred ProviderCredential) ([]windsurfTarget, string, error) {
	if rawBase := strings.TrimSpace(cred.BaseURL); rawBase != "" {
		parsed, err := validateLoopbackBaseURL(rawBase)
		if err != nil {
			return nil, "windsurf-manual", err
		}
		csrf := strings.TrimSpace(cred.CSRFToken)
		if csrf == "" {
			csrf = cred.HeaderValue("x-codeium-csrf-token")
		}
		return []windsurfTarget{{baseURL: parsed.String(), csrfToken: csrf}}, "windsurf-manual", nil
	}
	return discoverWindsurfTargets(ctx), "windsurf-local", nil
}

func discoverWindsurfTargets(ctx context.Context) []windsurfTarget {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return nil
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// Use -ww so macOS does not truncate long command lines (like --csrf_token) to 80 columns.
	out, err := exec.CommandContext(cmdCtx, "ps", "-ww", "-axo", "uid=,pid=,command=").Output()
	if err != nil {
		return nil
	}
	return windsurfTargetsFromProcessList(ctx, string(out), os.Getuid(), discoverWindsurfListeningPorts)
}

func windsurfTargetsFromProcessList(ctx context.Context, processList string, currentUID int, portFinder func(context.Context, int) []int) []windsurfTarget {
	var targets []windsurfTarget
	seenTarget := map[string]bool{}
	for _, line := range strings.Split(processList, "\n") {
		uid, pid, command, ok := parsePSProcessLine(line)
		if !ok || uid != currentUID {
			continue
		}
		lower := strings.ToLower(command)
		if !strings.Contains(lower, "language_server") {
			continue
		}
		// Never accidentally probe AntiGravity's own language server.
		if strings.Contains(lower, "antigravity") {
			continue
		}
		if !strings.Contains(lower, "windsurf") && !strings.Contains(lower, "codeium") {
			continue
		}
		csrf := extractProcessArg(command, "--csrf_token")
		if csrf == "" {
			csrf = extractProcessArg(command, "--extension_server_csrf_token")
		}
		ports := []int{}
		seenPort := map[int]bool{}
		addPort := func(p int) {
			if p > 0 && p < 65536 && !seenPort[p] {
				seenPort[p] = true
				ports = append(ports, p)
			}
		}
		for _, p := range portFinder(ctx, pid) {
			addPort(p)
		}
		if extPort := extractProcessArg(command, "--extension_server_port"); extPort != "" {
			if p, err := strconv.Atoi(extPort); err == nil {
				addPort(p)
			}
		}
		for _, port := range ports {
			for _, scheme := range []string{"https", "http"} {
				baseURL := fmt.Sprintf("%s://127.0.0.1:%d", scheme, port)
				key := baseURL + "|" + csrf
				if seenTarget[key] {
					continue
				}
				seenTarget[key] = true
				targets = append(targets, windsurfTarget{baseURL: baseURL, csrfToken: csrf})
			}
		}
	}
	return targets
}

func discoverWindsurfListeningPorts(ctx context.Context, pid int) []int {
	cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	lsofBin := "lsof"
	if _, err := exec.LookPath(lsofBin); err != nil {
		lsofBin = "/usr/sbin/lsof"
	}
	out, err := exec.CommandContext(cmdCtx, lsofBin, "-nP", "-a", "-p", strconv.Itoa(pid), "-iTCP", "-sTCP:LISTEN").Output()
	if err != nil {
		return nil
	}
	var ports []int
	seen := map[int]bool{}
	for _, m := range lsofListenPortRE.FindAllStringSubmatch(string(out), -1) {
		if len(m) < 2 {
			continue
		}
		p, err := strconv.Atoi(m[1])
		if err != nil || p <= 0 || p >= 65536 || seen[p] {
			continue
		}
		seen[p] = true
		ports = append(ports, p)
	}
	return ports
}

func windsurfRequestPayload(apiKey string) []byte {
	meta := map[string]string{
		"ideName":       "windsurf",
		"extensionName": "windsurf",
		"locale":        "en",
	}
	if strings.TrimSpace(apiKey) != "" {
		meta["apiKey"] = strings.TrimSpace(apiKey)
	}
	raw, _ := json.Marshal(map[string]any{"metadata": meta})
	return raw
}

func (w *Windsurf) fetch(ctx context.Context, baseURL, csrfToken, apiKey string, customHeaders map[string]string) (*windsurfUserStatusResponse, error) {
	payload := windsurfRequestPayload(apiKey)
	base := strings.TrimRight(baseURL, "/")
	// Local Windsurf language servers expose LanguageServerService/GetUserStatus;
	// fall back to SeatManagementService/GetUserStatus on 404/Unimplemented for custom proxies.
	paths := []string{windsurfLanguageServerPath, windsurfSeatManagementPath}
	if strings.Contains(base, "/GetUserStatus") {
		paths = []string{""}
	}

	var lastErr error
	for _, path := range paths {
		out, statusCode, err := w.postGetUserStatus(ctx, base+path, payload, csrfToken, customHeaders)
		if err == nil {
			return out, nil
		}
		lastErr = err
		// Only try the alternate RPC path when the first path was not found / unimplemented.
		if statusCode != http.StatusNotFound && statusCode != http.StatusNotImplemented {
			break
		}
	}
	return nil, lastErr
}

func (w *Windsurf) postGetUserStatus(ctx context.Context, endpoint string, payload []byte, csrfToken string, customHeaders map[string]string) (*windsurfUserStatusResponse, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if csrfToken != "" {
		req.Header.Set("X-Codeium-Csrf-Token", csrfToken)
	}
	applyCustomHeaders(req, customHeaders)
	resp, err := w.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("windsurf returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	var out windsurfUserStatusResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, resp.StatusCode, err
	}
	if out.UserStatus == nil {
		return nil, resp.StatusCode, errors.New("windsurf response missing userStatus")
	}
	return &out, resp.StatusCode, nil
}

func windsurfQuotaWindows(resp *windsurfUserStatusResponse) []domain.QuotaWindow {
	if resp == nil || resp.UserStatus == nil || resp.UserStatus.PlanStatus == nil {
		return []domain.QuotaWindow{}
	}
	ps := resp.UserStatus.PlanStatus
	reset := parseFlexibleTime(ps.PlanEnd)
	windows := []domain.QuotaWindow{}

	// In Windsurf's PlanStatus protobuf, available*Credits represents the total credit pool
	// allocated for the current period (often stored in hundredths, e.g. 50000 = 500 credits),
	// and used*Credits is the consumed amount (omitted by Proto3 JSON when zero).
	add := func(key, label string, monthly, available, used *float64) {
		var total float64
		if available != nil && *available > 0 {
			total = *available
		} else if monthly != nil && *monthly > 0 {
			total = *monthly
		}
		if total <= 0 {
			return
		}
		var usedVal float64
		if used != nil {
			usedVal = *used
			// Guard against payloads where available holds remaining rather than total pool.
			if available != nil && monthly != nil && *monthly > 0 && usedVal > *available && *monthly >= usedVal {
				total = *monthly
			}
		}
		usedPct := clampPercent((usedVal / total) * 100)
		windows = append(windows, domain.QuotaWindow{
			Key:              key,
			Label:            label,
			UsedPercent:      usedPct,
			RemainingPercent: 100 - usedPct,
			ResetsAt:         reset,
		})
	}

	var monthlyPrompt, monthlyFlow *float64
	if ps.PlanInfo != nil {
		monthlyPrompt = ps.PlanInfo.MonthlyPromptCredits
		monthlyFlow = ps.PlanInfo.MonthlyFlowCredits
	}
	add("prompt_credits", "Prompts", monthlyPrompt, ps.AvailablePromptCredits, ps.UsedPromptCredits)
	add("flow_credits", "Flows", monthlyFlow, ps.AvailableFlowCredits, ps.UsedFlowCredits)
	add("flex_credits", "Flex", nil, ps.AvailableFlexCredits, ps.UsedFlexCredits)
	return windows
}
