package providers

// plan_antigravity.go probes the local AntiGravity language server.
//
// The provider is marked beta because the local protocol is undocumented.
// We never spawn the server. The current app publishes its connection details
// in a local daemon descriptor. Older servers publish them in process flags.

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type antigravityUserStatusResponse struct {
	UserStatus   *antigravityUserStatus `json:"userStatus,omitempty"`
	Message      string                 `json:"message,omitempty"`
	QuotaSummary []MenubarPlanQuota     `json:"-"`
}

type antigravityUserStatus struct {
	PlanName               string                             `json:"planName,omitempty"`
	MonthlyCredits         *float64                           `json:"monthlyCredits,omitempty"`
	PromptCredits          *float64                           `json:"promptCredits,omitempty"`
	Quotas                 []antigravityQuotaEnvelope         `json:"quotas,omitempty"`
	PlanStatus             *antigravityPlanStatus             `json:"planStatus,omitempty"`
	CascadeModelConfigData *antigravityCascadeModelConfigData `json:"cascadeModelConfigData,omitempty"`
}

type antigravityQuotaEnvelope struct {
	Key              string   `json:"key"`
	Label            string   `json:"label"`
	UsedPercent      *float64 `json:"usedPercent"`
	RemainingPercent *float64 `json:"remainingPercent"`
	ResetsAt         string   `json:"resetsAt"`
}

type antigravityPlanStatus struct {
	AvailablePromptCredits *float64             `json:"availablePromptCredits,omitempty"`
	PlanInfo               *antigravityPlanInfo `json:"planInfo,omitempty"`
}

type antigravityPlanInfo struct {
	PlanName             string `json:"planName,omitempty"`
	MonthlyPromptCredits *int   `json:"monthlyPromptCredits,omitempty"`
}

type antigravityCascadeModelConfigData struct {
	ClientModelConfigs []antigravityClientModelConfig `json:"clientModelConfigs,omitempty"`
}

type antigravityClientModelConfig struct {
	Label        string                   `json:"label,omitempty"`
	ModelOrAlias *antigravityModelOrAlias `json:"modelOrAlias,omitempty"`
	QuotaInfo    *antigravityQuotaInfo    `json:"quotaInfo,omitempty"`
}

type antigravityModelOrAlias struct {
	Model string `json:"model,omitempty"`
}

type antigravityQuotaInfo struct {
	RemainingFraction float64 `json:"remainingFraction"`
	ResetTime         string  `json:"resetTime,omitempty"`
}

type antigravityConnectionCandidate struct {
	Port      int
	CSRFToken string
	HTTPSOnly bool
	HTTPOnly  bool
}

const antigravityLanguageServerPath = "/exa.language_server_pb.LanguageServerService"

type AntigravityPlanOptions struct {
	LocalDiscovery  bool
	ManualBaseURL   string
	ManualCSRFToken string
}

// LoadAntigravityPlan probes the local language server. fetcher is injected
// for tests; production callers pass nil.
func LoadAntigravityPlan(now time.Time, localDiscovery bool, fetcher func(ctx context.Context) (*antigravityUserStatusResponse, error)) PlanProviderResult {
	return LoadAntigravityPlanWithContext(context.Background(), now, AntigravityPlanOptions{LocalDiscovery: localDiscovery}, fetcher)
}

func LoadAntigravityPlanWithOptions(now time.Time, opts AntigravityPlanOptions, fetcher func(ctx context.Context) (*antigravityUserStatusResponse, error)) PlanProviderResult {
	return LoadAntigravityPlanWithContext(context.Background(), now, opts, fetcher)
}

func LoadAntigravityPlanWithContext(parentCtx context.Context, now time.Time, opts AntigravityPlanOptions, fetcher func(ctx context.Context) (*antigravityUserStatusResponse, error)) PlanProviderResult {
	opts.ManualBaseURL = strings.TrimSpace(opts.ManualBaseURL)
	opts.ManualCSRFToken = strings.TrimSpace(opts.ManualCSRFToken)
	card := MenubarPlanCard{
		Provider:    PlanProviderAntiGravity,
		DisplayName: "AntiGravity",
		Status:      PlanStatusNotRunning,
		Beta:        true,
		Detail:      "AntiGravity local server unreachable.",
	}
	source := "antigravity-local"
	if opts.ManualBaseURL != "" {
		source = "antigravity-manual"
	}

	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(parentCtx, 4*time.Second)
	defer cancel()

	var resp *antigravityUserStatusResponse
	var err error
	if fetcher != nil {
		resp, err = fetcher(ctx)
	} else {
		resp, source, err = fetchAntigravityHTTPWithSource(ctx, opts)
	}
	if err != nil {
		card.Status = PlanStatusNotRunning
		card.Source = source
		card.Detail = sanitizeAntigravityErrMessage(err)
		if opts.ManualBaseURL != "" && card.Detail == "AntiGravity local server unreachable." {
			card.Detail = "AntiGravity manual endpoint is unreachable or rejected the CSRF token."
		} else if !opts.LocalDiscovery && card.Detail == "AntiGravity local server unreachable." {
			card.Detail = "AntiGravity local server unreachable. Enable local discovery in settings if the CLI uses a random port."
		} else if opts.LocalDiscovery && card.Detail == "AntiGravity local server unreachable." && antigravityAppInstalled() {
			card.Detail = "Open AntiGravity to expose the local quota server."
		}
		// Beta provider failure is non-fatal — do not bubble Err to the
		// snapshot Errors[] array, so a missing AntiGravity install never
		// shows as a Decade error in the popover.
		return PlanProviderResult{Card: card}
	}

	if resp == nil || (resp.UserStatus == nil && len(resp.QuotaSummary) == 0) {
		card.Status = PlanStatusNotConfigured
		card.Detail = "AntiGravity is reachable but no user is signed in."
		return PlanProviderResult{Card: card}
	}

	card.Status = PlanStatusSupported
	card.Source = source
	card.Plan = antigravityPlanName(resp.UserStatus)
	if len(resp.QuotaSummary) > 0 {
		card.Quotas, card.SourceState = resp.QuotaSummary, PlanSourceStateConfirmed
		for index := range card.Quotas {
			quota := &card.Quotas[index]
			if reset, err := time.Parse(time.RFC3339, quota.ResetsAt); err == nil {
				quota.Stale = now.After(reset.Add(time.Minute))
			}
		}
	} else {
		card.Quotas, card.SourceState = antigravityQuotasWithState(resp.UserStatus, now)
	}
	if card.SourceState == "" {
		card.SourceState = PlanSourceStateEstimated
	}

	if len(card.Quotas) == 0 {
		card.Detail = "AntiGravity is reachable but did not expose quota data yet."
	} else {
		card.Detail = ""
	}
	card = stampPlanCard(card, card.Source, card.SourceState, now, now)
	return PlanProviderResult{Card: card}
}

func antigravityAppInstalled() bool {
	for _, path := range []string{"/Applications/Antigravity.app", "/Applications/Antigravity IDE.app"} {
		if _, err := os.Stat(path); err == nil {
			return true
		}
	}
	return false
}

// fetchAntigravityHTTP is the production probe. It starts with known loopback
// ports, and optionally prepends local process-discovered candidates.
func fetchAntigravityHTTP(ctx context.Context, localDiscovery bool) (*antigravityUserStatusResponse, error) {
	resp, _, err := fetchAntigravityHTTPWithSource(ctx, AntigravityPlanOptions{LocalDiscovery: localDiscovery})
	return resp, err
}

func fetchAntigravityHTTPWithSource(ctx context.Context, opts AntigravityPlanOptions) (*antigravityUserStatusResponse, string, error) {
	opts.ManualBaseURL = strings.TrimSpace(opts.ManualBaseURL)
	opts.ManualCSRFToken = strings.TrimSpace(opts.ManualCSRFToken)
	if opts.ManualBaseURL == "" {
		if v := strings.TrimSpace(os.Getenv("DECADE_ANTIGRAVITY_BASE_URL")); v != "" {
			opts.ManualBaseURL = v
		}
	}
	if opts.ManualCSRFToken == "" {
		opts.ManualCSRFToken = strings.TrimSpace(os.Getenv("DECADE_ANTIGRAVITY_CSRF_TOKEN"))
	}
	body := []byte(`{"metadata":{"ideName":"antigravity","extensionName":"antigravity","locale":"en"}}`)
	var lastErr error
	if opts.ManualBaseURL != "" {
		base, parsed, err := normalizeAntigravityManualBase(opts.ManualBaseURL)
		if err != nil {
			return nil, "antigravity-manual", err
		}
		client := antigravityManualHTTPClient(parsed)
		defer client.CloseIdleConnections()
		if out, err := fetchAntigravityEndpoint(ctx, client, base, body, opts.ManualCSRFToken); err == nil {
			return out, "antigravity-manual", nil
		} else {
			lastErr = err
		}
	}
	candidates := []antigravityConnectionCandidate{}
	if v := antigravityPortsFromEnv(); len(v) > 0 {
		for _, port := range v {
			candidates = append(candidates, antigravityConnectionCandidate{Port: port})
		}
	} else {
		for _, port := range []int{27015, 27016, 32145, 9292} {
			candidates = append(candidates, antigravityConnectionCandidate{Port: port})
		}
	}
	if opts.LocalDiscovery {
		candidates = append(discoverAntigravityConnections(ctx), candidates...)
	}
	candidates = dedupeAntigravityCandidates(candidates)

	transport := &http.Transport{
		ResponseHeaderTimeout: 2 * time.Second,
		TLSHandshakeTimeout:   2 * time.Second,
		IdleConnTimeout:       2 * time.Second,
		// AntiGravity uses self-signed certs on loopback. We restrict the
		// transport to 127.0.0.1 via a custom DialContext so the relaxed TLS
		// validation can never apply to anything outside the local host.
		DialContext: loopbackOnlyDialContext,
		// Explicitly disable proxy resolution. Without this, Go's default
		// transport consults HTTP(S)_PROXY / system proxy settings, which
		// could route the request through a corporate MITM proxy whose cert
		// would be silently accepted by InsecureSkipVerify below — defeating
		// the loopback-only guarantee.
		Proxy: nil,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		},
	}
	client := newAntigravityHTTPClient(transport)
	defer client.CloseIdleConnections()

	for _, candidate := range candidates {
		schemes := []string{"https", "http"}
		if candidate.HTTPSOnly {
			schemes = schemes[:1]
		} else if candidate.HTTPOnly {
			schemes = schemes[1:]
		}
		for _, scheme := range schemes {
			base := fmt.Sprintf("%s://127.0.0.1:%d%s", scheme, candidate.Port, antigravityLanguageServerPath)
			out, err := fetchAntigravityEndpoint(ctx, client, base, body, candidate.CSRFToken)
			if err == nil {
				return out, "antigravity-local", nil
			}
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = errors.New("no listening port")
	}
	return nil, "antigravity-local", lastErr
}

func normalizeAntigravityManualBase(raw string) (string, *url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", nil, err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", nil, fmt.Errorf("antigravity manual base must use http or https")
	}
	if strings.TrimSpace(u.Host) == "" {
		return "", nil, fmt.Errorf("antigravity manual base must include host")
	}
	if !isLoopbackHost(u.Hostname()) {
		return "", nil, fmt.Errorf("antigravity manual base must use a loopback host")
	}
	u.RawQuery = ""
	u.Fragment = ""
	path := strings.TrimRight(u.Path, "/")
	path = strings.TrimSuffix(path, "/GetUserStatus")
	path = strings.TrimSuffix(path, "/GetUnleashData")
	path = strings.TrimSuffix(path, "/RetrieveUserQuotaSummary")
	if path == "" {
		path = antigravityLanguageServerPath
	} else if !strings.Contains(path, "LanguageServerService") {
		path += antigravityLanguageServerPath
	}
	u.Path = path
	return strings.TrimRight(u.String(), "/"), u, nil
}

func antigravityManualHTTPClient(u *url.URL) *http.Client {
	host := ""
	if u != nil {
		host = u.Hostname()
	}
	transport := &http.Transport{
		Proxy:                 nil,
		ResponseHeaderTimeout: 2 * time.Second,
		TLSHandshakeTimeout:   2 * time.Second,
		IdleConnTimeout:       2 * time.Second,
	}
	if isLoopbackHost(host) {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	return newAntigravityHTTPClient(transport)
}

func newAntigravityHTTPClient(transport *http.Transport) *http.Client {
	return &http.Client{
		Timeout:   3 * time.Second,
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func isLoopbackHost(host string) bool {
	host = strings.Trim(strings.ToLower(host), "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func fetchAntigravityEndpoint(ctx context.Context, client *http.Client, base string, body []byte, csrfToken string) (*antigravityUserStatusResponse, error) {
	var summary antigravityQuotaSummaryResponse
	var status antigravityUserStatusResponse
	// Newer servers no longer expose GetUnleashData. The authenticated
	// endpoints themselves establish whether the connection works.
	if err := antigravityRequest(ctx, client, base+"/RetrieveUserQuotaSummary", body, csrfToken, &summary); err == nil {
		status.QuotaSummary = summary.quotas()
	}
	err := antigravityRequest(ctx, client, base+"/GetUserStatus", body, csrfToken, &status)
	if err != nil && len(status.QuotaSummary) == 0 {
		return nil, err
	}
	return &status, nil
}

func antigravityRequest(ctx context.Context, client *http.Client, endpoint string, body []byte, csrfToken string, out any) error {
	req, err := newAntigravityRequest(ctx, endpoint, body, csrfToken)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("antigravity HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func newAntigravityRequest(ctx context.Context, endpoint string, body []byte, csrfToken string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if csrfToken != "" {
		req.Header.Set("X-Codeium-Csrf-Token", csrfToken)
	}
	return req, nil
}

func antigravityPlanName(status *antigravityUserStatus) string {
	if status == nil {
		return ""
	}
	if strings.TrimSpace(status.PlanName) != "" {
		return strings.TrimSpace(status.PlanName)
	}
	if status.PlanStatus != nil && status.PlanStatus.PlanInfo != nil {
		return strings.TrimSpace(status.PlanStatus.PlanInfo.PlanName)
	}
	return ""
}

func antigravityQuotas(status *antigravityUserStatus, now time.Time) []MenubarPlanQuota {
	quotas, _ := antigravityQuotasWithState(status, now)
	return quotas
}

func antigravityQuotasWithState(status *antigravityUserStatus, now time.Time) ([]MenubarPlanQuota, string) {
	if status == nil {
		return nil, ""
	}
	if len(status.Quotas) > 0 {
		out := []MenubarPlanQuota{}
		for _, q := range status.Quotas {
			key, label := normalizeAntigravityQuotaKeyLabel(q.Key, q.Label)
			used, remaining, ok := antigravityQuotaPercents(q.UsedPercent, q.RemainingPercent)
			if !ok {
				continue
			}
			mq := MenubarPlanQuota{
				Key:              key,
				Label:            label,
				UsedPercent:      used,
				RemainingPercent: remaining,
				ResetsAt:         q.ResetsAt,
			}
			if t, err := time.Parse(time.RFC3339, q.ResetsAt); err == nil {
				mq.Stale = now.After(t.Add(time.Minute))
			}
			out = append(out, safeNormalizeQuota(mq))
		}
		return out, PlanSourceStateConfirmed
	}
	if quotas := antigravityQuotasFromModelConfigs(status.CascadeModelConfigData, now); len(quotas) > 0 {
		return quotas, PlanSourceStateEstimated
	}
	quotas := antigravityCreditQuotas(status)
	if len(quotas) > 0 {
		return quotas, PlanSourceStateEstimated
	}
	return nil, ""
}

func antigravityQuotasFromModelConfigs(data *antigravityCascadeModelConfigData, now time.Time) []MenubarPlanQuota {
	if data == nil {
		return nil
	}
	type acc struct {
		key       string
		label     string
		remaining float64
		count     int
		reset     string
	}
	groups := map[string]*acc{
		"claude_gpt":   {key: "combined", label: "Claude"},
		"gemini_pro":   {key: "gemini_pro", label: "Pro"},
		"gemini_flash": {key: "gemini_flash", label: "Flash"},
	}
	for _, cfg := range data.ClientModelConfigs {
		if cfg.QuotaInfo == nil {
			continue
		}
		model := ""
		if cfg.ModelOrAlias != nil {
			model = cfg.ModelOrAlias.Model
		}
		key := antigravityQuotaGroup(model, cfg.Label)
		group := groups[key]
		if group == nil {
			group = &acc{key: key, label: key}
			groups[key] = group
		}
		remaining := cfg.QuotaInfo.RemainingFraction
		if remaining < 0 {
			remaining = 0
		}
		if remaining > 1 {
			remaining = 1
		}
		if group.count == 0 || remaining < group.remaining {
			group.remaining = remaining
		}
		group.count++
		if group.reset == "" || resetBefore(cfg.QuotaInfo.ResetTime, group.reset) {
			group.reset = cfg.QuotaInfo.ResetTime
		}
	}
	order := []string{"claude_gpt", "gemini_pro", "gemini_flash"}
	out := []MenubarPlanQuota{}
	for _, key := range order {
		group := groups[key]
		if group == nil || group.count == 0 {
			continue
		}
		remaining := group.remaining
		q := MenubarPlanQuota{
			Key:              group.key,
			Label:            group.label,
			RemainingPercent: remaining * 100,
			UsedPercent:      100 - remaining*100,
			ResetsAt:         group.reset,
		}
		if t, err := time.Parse(time.RFC3339, group.reset); err == nil {
			q.Stale = now.After(t.Add(time.Minute))
		}
		out = append(out, safeNormalizeQuota(q))
	}
	return out
}

func normalizeAntigravityQuotaKeyLabel(key, label string) (string, string) {
	group := antigravityQuotaGroup(key, label)
	switch group {
	case "gemini_pro":
		return PlanQuotaGeminiPro, "Pro"
	case "gemini_flash":
		return PlanQuotaGeminiFlash, "Flash"
	default:
		return PlanQuotaCombined, "Claude"
	}
}

func antigravityQuotaPercents(used, remaining *float64) (float64, float64, bool) {
	switch {
	case used != nil && remaining != nil:
		return *used, *remaining, true
	case used != nil:
		return *used, 100 - *used, true
	case remaining != nil:
		return 100 - *remaining, *remaining, true
	default:
		return 0, 0, false
	}
}

func antigravityCreditQuotas(status *antigravityUserStatus) []MenubarPlanQuota {
	if status == nil {
		return nil
	}
	var monthly *float64
	var available *float64
	if status.MonthlyCredits != nil {
		monthly = status.MonthlyCredits
	}
	if status.PromptCredits != nil {
		available = status.PromptCredits
	}
	if status.PlanStatus != nil {
		if status.PlanStatus.PlanInfo != nil && status.PlanStatus.PlanInfo.MonthlyPromptCredits != nil {
			v := float64(*status.PlanStatus.PlanInfo.MonthlyPromptCredits)
			monthly = &v
		}
		if status.PlanStatus.AvailablePromptCredits != nil {
			available = status.PlanStatus.AvailablePromptCredits
		}
	}
	if monthly == nil || available == nil || *monthly <= 0 {
		return nil
	}
	remaining := *available / *monthly * 100
	return []MenubarPlanQuota{safeNormalizeQuota(MenubarPlanQuota{
		Key:              PlanQuotaCombined,
		Label:            "Credits",
		UsedPercent:      100 - remaining,
		RemainingPercent: remaining,
	})}
}

func antigravityQuotaGroup(model, label string) string {
	text := strings.ToLower(strings.TrimSpace(model) + " " + strings.TrimSpace(label))
	switch {
	case strings.Contains(text, "gemini") && strings.Contains(text, "flash"):
		return "gemini_flash"
	case strings.Contains(text, "gemini"):
		return "gemini_pro"
	default:
		return "claude_gpt"
	}
}

func resetBefore(a, b string) bool {
	if strings.TrimSpace(a) == "" {
		return false
	}
	if strings.TrimSpace(b) == "" {
		return true
	}
	at, aerr := time.Parse(time.RFC3339, a)
	bt, berr := time.Parse(time.RFC3339, b)
	if aerr != nil || berr != nil {
		return a < b
	}
	return at.Before(bt)
}

// loopbackOnlyDialContext rejects connections to anything other than
// 127.0.0.1 / ::1. The closure is safe to share across requests because it
// has no state.
func loopbackOnlyDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	switch host {
	case "127.0.0.1", "::1", "localhost":
	default:
		return nil, fmt.Errorf("antigravity transport refusing non-loopback host %q", host)
	}
	d := net.Dialer{Timeout: 2 * time.Second}
	return d.DialContext(ctx, network, net.JoinHostPort(host, port))
}

// antigravityPortsFromEnv allows tests / advanced users to point at a
// custom port. Comma-separated list of integers.
func antigravityPortsFromEnv() []int {
	v := strings.TrimSpace(os.Getenv("DECADE_ANTIGRAVITY_PORTS"))
	if v == "" {
		return nil
	}
	out := []int{}
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(part, "%d", &n); err == nil && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

func discoverAntigravityConnections(ctx context.Context) []antigravityConnectionCandidate {
	out, err := exec.CommandContext(ctx, "ps", "-ww", "-axo", "uid=,pid=,command=").Output()
	if err != nil {
		return nil
	}
	processList, uid := string(out), os.Getuid()
	var candidates []antigravityConnectionCandidate
	if home, err := os.UserHomeDir(); err == nil {
		dir := filepath.Join(home, ".gemini", "antigravity", "daemon")
		candidates = antigravityDaemonConnections(ctx, dir, processList, uid, discoverAntigravityPortsForPID)
	}
	return append(candidates, antigravityCandidatesFromProcessList(ctx, processList, uid, discoverAntigravityPortsForPID)...)
}

func antigravityCandidatesFromProcessList(ctx context.Context, processList string, currentUID int, portFinder func(context.Context, int) []int) []antigravityConnectionCandidate {
	candidates := []antigravityConnectionCandidate{}
	for _, line := range strings.Split(processList, "\n") {
		line = strings.TrimSpace(line)
		uid, pid, command, ok := parsePSProcessLine(line)
		if !ok || uid != currentUID {
			continue
		}
		lower := strings.ToLower(command)
		isAgyCLI := isAntigravityCLIProcess(command)
		if !isAgyCLI && !strings.Contains(lower, "antigravity") && !strings.Contains(lower, "language_server") {
			continue
		}
		if !isAgyCLI && !strings.Contains(lower, "csrf") && !strings.Contains(lower, "extension_server") {
			continue
		}
		csrf := extractProcessArg(command, "--csrf_token")
		if csrf == "" {
			csrf = extractProcessArg(command, "--extension_server_csrf_token")
		}
		for _, port := range portFinder(ctx, pid) {
			candidates = append(candidates, antigravityConnectionCandidate{Port: port, CSRFToken: csrf})
		}
		if portText := extractProcessArg(command, "--extension_server_port"); portText != "" {
			if port, err := strconv.Atoi(portText); err == nil && port > 0 {
				candidates = append(candidates, antigravityConnectionCandidate{Port: port, CSRFToken: csrf})
			}
		}
	}
	return candidates
}

func parsePSProcessLine(line string) (uid, pid int, command string, ok bool) {
	fields := strings.Fields(line)
	if len(fields) < 3 {
		return 0, 0, "", false
	}
	uid, err := strconv.Atoi(fields[0])
	if err != nil || uid < 0 {
		return 0, 0, "", false
	}
	pid, err = strconv.Atoi(fields[1])
	if err != nil || pid <= 0 {
		return 0, 0, "", false
	}
	return uid, pid, strings.Join(fields[2:], " "), true
}

func isAntigravityCLIProcess(command string) bool {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return false
	}
	// The standalone CLI starts the same local quota service, but its argv is
	// usually just "agy" without the IDE language-server flags.
	exe := strings.Trim(fields[0], `"'`)
	base := strings.ToLower(filepath.Base(exe))
	return base == "agy"
}

func firstPID(line string) (int, bool) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return 0, false
	}
	pid, err := strconv.Atoi(fields[0])
	return pid, err == nil && pid > 0
}

func extractProcessArg(commandLine, name string) string {
	fields := strings.Fields(commandLine)
	for i, field := range fields {
		field = strings.Trim(field, `"'`)
		if field == name && i+1 < len(fields) {
			return strings.Trim(fields[i+1], `"'`)
		}
		if strings.HasPrefix(field, name+"=") {
			return strings.Trim(strings.TrimPrefix(field, name+"="), `"'`)
		}
	}
	return ""
}

var lsofListenPortRE = regexp.MustCompile(`:(\d+)\s+\(LISTEN\)`)

func discoverAntigravityPortsForPID(ctx context.Context, pid int) []int {
	out, err := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-a", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return nil
	}
	seen := map[int]bool{}
	ports := []int{}
	for _, match := range lsofListenPortRE.FindAllStringSubmatch(string(out), -1) {
		if len(match) < 2 {
			continue
		}
		port, err := strconv.Atoi(match[1])
		if err != nil || port <= 0 || seen[port] {
			continue
		}
		seen[port] = true
		ports = append(ports, port)
	}
	return ports
}

func dedupeAntigravityCandidates(in []antigravityConnectionCandidate) []antigravityConnectionCandidate {
	seen := map[string]bool{}
	out := []antigravityConnectionCandidate{}
	for _, candidate := range in {
		if candidate.Port <= 0 {
			continue
		}
		key := fmt.Sprintf("%d/%s/%t/%t", candidate.Port, candidate.CSRFToken, candidate.HTTPSOnly, candidate.HTTPOnly)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, candidate)
	}
	return out
}

func sanitizeAntigravityErrMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if strings.Contains(msg, "antigravity HTTP 401") || strings.Contains(msg, "antigravity HTTP 403") {
		return "AntiGravity local server requires local discovery permission."
	}
	if strings.Contains(msg, "127.0.0.1") {
		// Trim noisy URLs to keep the popover compact.
		return "AntiGravity local server unreachable."
	}
	return msg
}
