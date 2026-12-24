package agents

// Antigravity parser — reads token usage through Antigravity's local Language Server RPC.
//
// Covers both products: Antigravity IDE (the editor) and Antigravity Hub (the
// standalone terminal).
//
// Legacy RPC collection requires a running Language Server:
//
//   1. Find the language_server process with ps, and take its CSRF token and PID.
//   2. Find the port it listens on with lsof.
//   3. Probe the port to confirm the RPC is up, preferring HTTPS over HTTP.
//   4. Walk the local conversations directory and call LoadTrajectory for each
//      one, which pulls it into the server's memory.
//   5. Call GetAllCascadeTrajectories for the conversation list.
//   6. Call GetCascadeTrajectoryGeneratorMetadata per conversation for its
//      token usage.
//
// The default Hub collector reads local SQLite files. RPC is opt-in.
//

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// antigravityLSType describes one flavour of Language Server to look for.
type antigravityLSType struct {
	Source     string // source name recorded on the bucket
	BinaryKey  string // substring that identifies the process in ps output
	Standalone bool   // true for Hub, which runs the server standalone
	AppDataDir string // subdirectory under ~/.gemini
}

var antigravityLSTypes = []antigravityLSType{
	// The IDE's main server: no --enable_lsp and no --standalone.
	{"antigravity-ide", "language_server_macos", false, "antigravity-ide"},
	// Hub, which always runs standalone.
	{"antigravity", "language_server", true, "antigravity"},
}

// Both the internal placeholder IDs and the responseModel strings the API
// returns map to the same display names.
var antigravityModelNames = map[string]string{
	// Placeholder IDs, the server's internal model identifiers.
	"MODEL_PLACEHOLDER_M16":            "Gemini 3.1 Pro (High)",     // gemini-pro-default
	"MODEL_PLACEHOLDER_M37":            "Gemini 3.1 Pro (High)",     // legacy, superseded by M16
	"MODEL_PLACEHOLDER_M36":            "Gemini 3.1 Pro (Low)",      // shares a quota pool with High
	"MODEL_PLACEHOLDER_M133":           "Gemini 3 Flash",            // checkpoint ghost, gemini-3-flash-b
	"MODEL_PLACEHOLDER_M132":           "Gemini 3.5 Flash",          // current, gemini-3-flash-agent
	"MODEL_PLACEHOLDER_M20":            "Gemini 3.5 Flash (Medium)", // gemini-3.5-flash-low
	"MODEL_PLACEHOLDER_M84":            "Gemini 3 Flash",            // legacy
	"MODEL_PLACEHOLDER_M47":            "Gemini 3 Flash",            // legacy
	"MODEL_PLACEHOLDER_M18":            "Gemini 3 Flash",            // legacy
	"MODEL_PLACEHOLDER_M35":            "Claude Sonnet 4.6 (Thinking)",
	"MODEL_PLACEHOLDER_M26":            "Claude Opus 4.6 (Thinking)",
	"MODEL_OPENAI_GPT_OSS_120B_MEDIUM": "GPT-OSS 120B (Medium)",

	// responseModel, the identifier the API actually returns. The -a/-b suffix
	// marks a checkpoint variant, not a version.
	"claude-opus-4-6-thinking":   "Claude Opus 4.6 (Thinking)",
	"claude-sonnet-4-6-thinking": "Claude Sonnet 4.6 (Thinking)",
	"gemini-pro-default":         "Gemini 3.1 Pro (High)",
	"gemini-3-flash-agent":       "Gemini 3.5 Flash",          // M132 responseModel
	"gemini-3-flash-a":           "Gemini 3.5 Flash",          // M132/M20 responseModel
	"gemini-3.5-flash-low":       "Gemini 3.5 Flash (Medium)", // M20 responseModel
	"gemini-3-flash-b":           "Gemini 3 Flash",            // M133 responseModel
}

// --- Server discovery ---

// antigravityLSInfo is one Language Server that discovery found.
type antigravityLSInfo struct {
	PID        int
	CSRFToken  string
	Port       int
	UseTLS     bool
	Source     string // "antigravity-ide" or "antigravity"
	AppDataDir string // subdirectory under ~/.gemini
}

var discoverAntigravityLSForReport = discoverAntigravityLS

func antigravityRPCReportEnabled() bool {
	return strings.TrimSpace(os.Getenv("DECADE_COLLECTOR_ENABLE_ANTIGRAVITY_RPC_USAGE")) == "1"
}

// discoverAntigravityLS finds every running Antigravity Language Server.
func discoverAntigravityLS() []antigravityLSInfo {
	// Take the process list from ps.
	out, err := exec.Command("ps", "-ax", "-o", "pid=,command=").Output()
	if err != nil {
		return nil
	}

	psOutput := string(out)
	var results []antigravityLSInfo

	for _, lst := range antigravityLSTypes {
		ls := discoverSingleLS(psOutput, lst)
		if ls != nil {
			results = append(results, *ls)
		}
	}
	return results
}

var csrfTokenRe = regexp.MustCompile(`--csrf_token\s+([^\s]+)`)

func discoverSingleLS(psOutput string, lst antigravityLSType) *antigravityLSInfo {
	lines := strings.Split(psOutput, "\n")

	// Keep only the lines that look like a Language Server.
	var candidates []string
	for _, line := range lines {
		if !strings.Contains(line, lst.BinaryKey) {
			continue
		}
		if !strings.Contains(line, "antigravity") {
			continue
		}
		// Tell the IDE's main server apart from a per-workspace LSP one.
		if !lst.Standalone {
			// The main server carries neither --enable_lsp nor --standalone.
			if strings.Contains(line, "--enable_lsp") || strings.Contains(line, "--standalone") {
				continue
			}
		} else {
			// Hub's server must carry --standalone.
			if !strings.Contains(line, "--standalone") {
				continue
			}
		}
		candidates = append(candidates, line)
	}

	if len(candidates) == 0 {
		return nil
	}

	// Use the first match.
	targetLine := candidates[0]

	// Pull the CSRF token out of the command line.
	csrfMatch := csrfTokenRe.FindStringSubmatch(targetLine)
	if csrfMatch == nil {
		return nil
	}
	csrfToken := csrfMatch[1]

	// Pull the PID.
	fields := strings.Fields(strings.TrimSpace(targetLine))
	if len(fields) == 0 {
		return nil
	}
	pidStr := strings.TrimSpace(fields[0])
	pid, err := strconv.Atoi(pidStr)
	if err != nil {
		return nil
	}

	// Find the listening port with lsof.
	ports := findLSPorts(pid)
	if len(ports) == 0 {
		return nil
	}

	// Confirm the port answers RPC.
	for _, port := range ports {
		if probeAntigravityPort(port, csrfToken, true) {
			return &antigravityLSInfo{
				PID: pid, CSRFToken: csrfToken, Port: port,
				UseTLS: true, Source: lst.Source, AppDataDir: lst.AppDataDir,
			}
		}
		if probeAntigravityPort(port, csrfToken, false) {
			return &antigravityLSInfo{
				PID: pid, CSRFToken: csrfToken, Port: port,
				UseTLS: false, Source: lst.Source, AppDataDir: lst.AppDataDir,
			}
		}
	}
	return nil
}

// findLSPorts returns the TCP ports the given PID listens on, via lsof.
func findLSPorts(pid int) []int {
	out, err := exec.Command("lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-a", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return nil
	}

	var ports []int
	portRe := regexp.MustCompile(`127\.0\.0\.1:(\d+)\s`)
	for _, line := range strings.Split(string(out), "\n") {
		if m := portRe.FindStringSubmatch(line); m != nil {
			if p, err := strconv.Atoi(m[1]); err == nil {
				ports = append(ports, p)
			}
		}
	}
	return ports
}

// probeAntigravityPort sends a cheap RPC to confirm the port really is the
// server's Connect-RPC endpoint rather than something else on the machine.
func probeAntigravityPort(port int, csrfToken string, useTLS bool) bool {
	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	url := fmt.Sprintf("%s://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetUnleashData", scheme, port)

	body := []byte(`{"metadata":{"ideName":"antigravity","extensionName":"antigravity"}}`)
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("x-codeium-csrf-token", csrfToken)

	client := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false
	}

	// A valid JSON body is what marks it as ours.
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return false
	}
	var result map[string]interface{}
	return json.Unmarshal(respBody, &result) == nil
}

// --- RPC ---

const antigravityDefaultRPCResponseMaxBytes int64 = 50 * 1024 * 1024

// antigravityRPCCall invokes one method on the server's Connect-RPC endpoint.
func antigravityRPCCall(ls *antigravityLSInfo, endpoint string, reqBody map[string]interface{}, timeoutSec int) (map[string]interface{}, error) {
	return antigravityRPCCallWithMaxBodyBytes(ls, endpoint, reqBody, timeoutSec, antigravityDefaultRPCResponseMaxBytes)
}

func antigravityRPCCallWithMaxBodyBytes(ls *antigravityLSInfo, endpoint string, reqBody map[string]interface{}, timeoutSec int, maxBodyBytes int64) (map[string]interface{}, error) {
	scheme := "http"
	if ls.UseTLS {
		scheme = "https"
	}
	url := fmt.Sprintf("%s://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/%s", scheme, ls.Port, endpoint)

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("x-codeium-csrf-token", ls.CSRFToken)

	client := &http.Client{
		Timeout: time.Duration(timeoutSec) * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("RPC %s: %w", endpoint, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("RPC %s: HTTP %d", endpoint, resp.StatusCode)
	}

	if maxBodyBytes <= 0 {
		maxBodyBytes = antigravityDefaultRPCResponseMaxBytes
	}
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("RPC %s: read body: %w", endpoint, err)
	}
	if int64(len(respBody)) > maxBodyBytes {
		return nil, fmt.Errorf("RPC %s: response exceeds %s", endpoint, antigravityFormatBytes(maxBodyBytes))
	}

	var result map[string]interface{}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("RPC %s: parse JSON: %w", endpoint, err)
	}
	return result, nil
}

// --- Budgets ---

const (
	antigravityDefaultTrajectoryLimit                = 200
	antigravityDefaultSessionLimit                   = 200
	antigravityDefaultTrajectoryRecentDays           = 30
	antigravityDefaultMetadataConcurrency            = 2
	antigravityDefaultMetadataFetchLimit             = 40
	antigravityDefaultMetadataResponseMaxBytes       = 8 * 1024 * 1024
	antigravityMaxMetadataConcurrency                = 8
	antigravityMaxMetadataResponseMaxBytes     int64 = 50 * 1024 * 1024
)

type antigravityScanBudget struct {
	TrajectoryLimit          int
	SessionLimit             int
	TrajectoryRecentWindow   time.Duration
	MetadataConcurrency      int
	MetadataFetchLimit       int
	MetadataResponseMaxBytes int64
}

func antigravityBudgetFromEnv() antigravityScanBudget {
	return normalizeAntigravityScanBudget(antigravityScanBudget{
		TrajectoryLimit:          antigravityEnvInt("DECADE_COLLECTOR_ANTIGRAVITY_TRAJECTORY_LIMIT", antigravityDefaultTrajectoryLimit, 0, 100000),
		SessionLimit:             antigravityEnvInt("DECADE_COLLECTOR_ANTIGRAVITY_SESSION_LIMIT", antigravityDefaultSessionLimit, 0, 100000),
		TrajectoryRecentWindow:   time.Duration(antigravityEnvInt("DECADE_COLLECTOR_ANTIGRAVITY_TRAJECTORY_RECENT_DAYS", antigravityDefaultTrajectoryRecentDays, 0, 3650)) * 24 * time.Hour,
		MetadataConcurrency:      antigravityEnvInt("DECADE_COLLECTOR_ANTIGRAVITY_METADATA_CONCURRENCY", antigravityDefaultMetadataConcurrency, 1, antigravityMaxMetadataConcurrency),
		MetadataFetchLimit:       antigravityEnvInt("DECADE_COLLECTOR_ANTIGRAVITY_METADATA_FETCH_LIMIT", antigravityDefaultMetadataFetchLimit, 0, 100000),
		MetadataResponseMaxBytes: int64(antigravityEnvInt("DECADE_COLLECTOR_ANTIGRAVITY_METADATA_RESPONSE_MAX_BYTES", antigravityDefaultMetadataResponseMaxBytes, 1024*1024, int(antigravityMaxMetadataResponseMaxBytes))),
	})
}

func normalizeAntigravityScanBudget(b antigravityScanBudget) antigravityScanBudget {
	if b.TrajectoryLimit < 0 {
		b.TrajectoryLimit = antigravityDefaultTrajectoryLimit
	}
	if b.SessionLimit < 0 {
		b.SessionLimit = antigravityDefaultSessionLimit
	}
	if b.TrajectoryRecentWindow < 0 {
		b.TrajectoryRecentWindow = time.Duration(antigravityDefaultTrajectoryRecentDays) * 24 * time.Hour
	}
	if b.MetadataConcurrency <= 0 || b.MetadataConcurrency > antigravityMaxMetadataConcurrency {
		b.MetadataConcurrency = antigravityDefaultMetadataConcurrency
	}
	if b.MetadataFetchLimit < 0 {
		b.MetadataFetchLimit = antigravityDefaultMetadataFetchLimit
	}
	if b.MetadataResponseMaxBytes < 1024*1024 || b.MetadataResponseMaxBytes > antigravityMaxMetadataResponseMaxBytes {
		b.MetadataResponseMaxBytes = antigravityDefaultMetadataResponseMaxBytes
	}
	return b
}

func antigravityEnvInt(name string, fallback, min, max int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < min || value > max {
		logf("  antigravity: ignoring invalid %s=%q (using %d)", name, raw, fallback)
		return fallback
	}
	return value
}

func antigravityFormatBytes(n int64) string {
	if n >= 1024*1024 {
		return fmt.Sprintf("%dMiB", n/(1024*1024))
	}
	if n >= 1024 {
		return fmt.Sprintf("%dKiB", n/1024)
	}
	return fmt.Sprintf("%dB", n)
}

// --- Fetching ---

// antigravityTrajectory is the metadata for one conversation.
type antigravityTrajectory struct {
	CascadeID        string
	Summary          string
	StepCount        int
	LastModifiedTime string
	Project          string
}

// fetchAntigravityTrajectories lists every conversation the server knows.
func fetchAntigravityTrajectories(ls *antigravityLSInfo) ([]antigravityTrajectory, error) {
	reqBody := map[string]interface{}{
		"metadata": map[string]interface{}{
			"ideName":       "antigravity",
			"extensionName": "antigravity",
		},
	}

	resp, err := antigravityRPCCall(ls, "GetAllCascadeTrajectories", reqBody, 10)
	if err != nil {
		return nil, err
	}

	summaries, _ := resp["trajectorySummaries"].(map[string]interface{})
	if summaries == nil {
		return nil, nil
	}

	var trajectories []antigravityTrajectory
	for cascadeID, dataRaw := range summaries {
		data, ok := dataRaw.(map[string]interface{})
		if !ok {
			continue
		}

		stepCount := int(antigravityParseInt64(data["stepCount"]))
		if stepCount == 0 {
			continue
		}

		// The project name comes from the first workspace.
		project := "unknown"
		if workspaces, ok := data["workspaces"].([]interface{}); ok && len(workspaces) > 0 {
			if ws, ok := workspaces[0].(map[string]interface{}); ok {
				if uri, ok := ws["workspaceFolderAbsoluteUri"].(string); ok && uri != "" {
					// Fall back to the directory name in the URI.
					uri = strings.TrimPrefix(uri, "file:///")
					uri = strings.TrimPrefix(uri, "file://")
					parts := strings.Split(uri, "/")
					if len(parts) > 0 {
						project = parts[len(parts)-1]
					}
				}
				// repository.computedName is the better name when present.
				if repo, ok := ws["repository"].(map[string]interface{}); ok {
					if name, ok := repo["computedName"].(string); ok && name != "" {
						parts := strings.Split(name, "/")
						project = parts[len(parts)-1]
					}
				}
			}
		}

		trajectories = append(trajectories, antigravityTrajectory{
			CascadeID:        cascadeID,
			Summary:          jsonString(data, "summary"),
			StepCount:        stepCount,
			LastModifiedTime: jsonString(data, "lastModifiedTime"),
			Project:          project,
		})
	}
	return trajectories, nil
}

// fetchAntigravityGMMetadata reads one conversation's GeneratorMetadata,
// which is where the token counts live.
func fetchAntigravityGMMetadata(ls *antigravityLSInfo, cascadeID string, maxBodyBytes int64) ([]map[string]interface{}, error) {
	reqBody := map[string]interface{}{
		"cascadeId": cascadeID,
		"metadata": map[string]interface{}{
			"ideName":       "antigravity",
			"extensionName": "antigravity",
		},
	}

	resp, err := antigravityRPCCallWithMaxBodyBytes(ls, "GetCascadeTrajectoryGeneratorMetadata", reqBody, 30, maxBodyBytes)
	if err != nil {
		return nil, err
	}

	rawGM, _ := resp["generatorMetadata"].([]interface{})
	if rawGM == nil {
		return nil, nil
	}

	var entries []map[string]interface{}
	for _, item := range rawGM {
		if gm, ok := item.(map[string]interface{}); ok {
			entries = append(entries, gm)
		}
	}
	return entries, nil
}
