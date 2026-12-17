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
	"path/filepath"
	"regexp"
	"sort"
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
	defer resp.Body.Close()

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
	defer resp.Body.Close()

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

// --- Loading conversations ---

type antigravityLocalTrajectoryFile struct {
	CascadeID string
	ModTime   time.Time
}

type antigravityLocalTrajectorySelection struct {
	Discovered map[string]bool
	Selected   map[string]bool
}

// loadAntigravityTrajectoriesWithinBudget pulls historical conversations into
// the server's memory so they can be queried.
//
// The server only keeps the active conversation loaded; anything older has to
// be requested explicitly with LoadTrajectory. Loading is not free, so this
// walks the local conversations directory and only loads what fits the budget
// and is not already resident.
func loadAntigravityTrajectoriesWithinBudget(ls *antigravityLSInfo, budget antigravityScanBudget, fullScan bool) antigravityLocalTrajectorySelection {
	budget = normalizeAntigravityScanBudget(budget)
	home, _ := os.UserHomeDir()
	convDir := filepath.Join(home, ".gemini", ls.AppDataDir, "conversations")
	if !fileExists(convDir) {
		return antigravityLocalTrajectorySelection{}
	}

	localFiles := listAntigravityLocalTrajectoryFiles(convDir)
	if len(localFiles) == 0 {
		return antigravityLocalTrajectorySelection{Discovered: map[string]bool{}, Selected: map[string]bool{}}
	}
	discoveredIDs := make(map[string]bool, len(localFiles))
	for _, f := range localFiles {
		discoveredIDs[f.CascadeID] = true
	}

	selectedIDs, skippedByBudget := selectAntigravityLocalTrajectoryIDs(localFiles, budget, time.Now(), fullScan)
	selectedIDSet := make(map[string]bool, len(selectedIDs))
	for _, id := range selectedIDs {
		selectedIDSet[id] = true
	}
	if skippedByBudget > 0 {
		recentLabel := "all"
		if budget.TrajectoryRecentWindow > 0 {
			recentLabel = budget.TrajectoryRecentWindow.String()
		}
		logf("  %s: local trajectory budget selected %d/%d conversations (limit=%d, recent=%s); skipped %d",
			ls.Source, len(selectedIDs), len(localFiles), budget.TrajectoryLimit, recentLabel, skippedByBudget)
	}
	if len(selectedIDs) == 0 {
		return antigravityLocalTrajectorySelection{Discovered: discoveredIDs, Selected: selectedIDSet}
	}

	// Which conversations are already resident.
	loadedIDs := make(map[string]bool)
	reqBody := map[string]interface{}{
		"metadata": map[string]interface{}{
			"ideName":       "antigravity",
			"extensionName": "antigravity",
		},
	}
	if resp, err := antigravityRPCCall(ls, "GetAllCascadeTrajectories", reqBody, 10); err == nil {
		if summaries, ok := resp["trajectorySummaries"].(map[string]interface{}); ok {
			for id := range summaries {
				loadedIDs[id] = true
			}
		}
	}

	// Load the rest.
	loadCount := 0
	for _, id := range selectedIDs {
		if loadedIDs[id] {
			continue
		}
		loadReq := map[string]interface{}{
			"cascadeId": id,
			"metadata": map[string]interface{}{
				"ideName":       "antigravity",
				"extensionName": "antigravity",
			},
		}
		if _, err := antigravityRPCCall(ls, "LoadTrajectory", loadReq, 5); err == nil {
			loadCount++
		}
	}

	if loadCount > 0 {
		logf("  %s: loaded %d/%d budgeted historical conversations", ls.Source, loadCount, len(selectedIDs))
	}
	return antigravityLocalTrajectorySelection{Discovered: discoveredIDs, Selected: selectedIDSet}
}

func listAntigravityLocalTrajectoryFiles(convDir string) []antigravityLocalTrajectoryFile {
	dirEntries, err := os.ReadDir(convDir)
	if err != nil {
		return nil
	}

	byID := make(map[string]time.Time)
	for _, de := range dirEntries {
		name := de.Name()
		var id string
		if strings.HasSuffix(name, ".db") {
			id = strings.TrimSuffix(name, ".db")
		} else if strings.HasSuffix(name, ".pb") {
			id = strings.TrimSuffix(name, ".pb")
		} else {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		if prev, ok := byID[id]; !ok || info.ModTime().After(prev) {
			byID[id] = info.ModTime()
		}
	}

	files := make([]antigravityLocalTrajectoryFile, 0, len(byID))
	for id, modTime := range byID {
		files = append(files, antigravityLocalTrajectoryFile{CascadeID: id, ModTime: modTime})
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].ModTime.Equal(files[j].ModTime) {
			return files[i].CascadeID < files[j].CascadeID
		}
		return files[i].ModTime.After(files[j].ModTime)
	})
	return files
}

func selectAntigravityLocalTrajectoryIDs(files []antigravityLocalTrajectoryFile, budget antigravityScanBudget, now time.Time, fullScan bool) ([]string, int) {
	budget = normalizeAntigravityScanBudget(budget)
	files = append([]antigravityLocalTrajectoryFile(nil), files...)
	sort.Slice(files, func(i, j int) bool {
		if files[i].ModTime.Equal(files[j].ModTime) {
			return files[i].CascadeID < files[j].CascadeID
		}
		return files[i].ModTime.After(files[j].ModTime)
	})
	if fullScan {
		selected := make([]string, 0, len(files))
		for _, f := range files {
			selected = append(selected, f.CascadeID)
		}
		return selected, 0
	}
	if budget.TrajectoryLimit <= 0 {
		return nil, len(files)
	}
	cutoff := time.Time{}
	if budget.TrajectoryRecentWindow > 0 {
		cutoff = now.Add(-budget.TrajectoryRecentWindow)
	}

	selected := make([]string, 0, minInt(len(files), budget.TrajectoryLimit))
	skipped := 0
	for _, f := range files {
		if !cutoff.IsZero() && f.ModTime.Before(cutoff) {
			skipped++
			continue
		}
		if len(selected) >= budget.TrajectoryLimit {
			skipped++
			continue
		}
		selected = append(selected, f.CascadeID)
	}
	return selected, skipped
}

func selectAntigravitySessionTrajectories(trajs []antigravityTrajectory, budget antigravityScanBudget, now time.Time, fullScan bool) ([]antigravityTrajectory, int) {
	budget = normalizeAntigravityScanBudget(budget)
	trajs = append([]antigravityTrajectory(nil), trajs...)
	sortAntigravityTrajectoriesNewestFirst(trajs)
	if fullScan {
		return trajs, 0
	}
	if budget.SessionLimit <= 0 {
		return nil, len(trajs)
	}
	cutoff := time.Time{}
	if budget.TrajectoryRecentWindow > 0 {
		cutoff = now.Add(-budget.TrajectoryRecentWindow)
	}

	selected := make([]antigravityTrajectory, 0, minInt(len(trajs), budget.SessionLimit))
	skipped := 0
	for _, traj := range trajs {
		modifiedAt := parseAntigravityLastModifiedTime(traj.LastModifiedTime)
		if !cutoff.IsZero() && !modifiedAt.IsZero() && modifiedAt.Before(cutoff) {
			skipped++
			continue
		}
		if len(selected) >= budget.SessionLimit {
			skipped++
			continue
		}
		selected = append(selected, traj)
	}
	return selected, skipped
}

type antigravityMetadataFetchSelection struct {
	Fetch        []antigravityTrajectory
	StaleCached  []antigravityTrajectory
	SkipUncached []antigravityTrajectory
}

func selectAntigravityMetadataFetches(trajs []antigravityTrajectory, sourceCache map[string]antigravityGMCacheEntry, budget antigravityScanBudget, fullScan bool) antigravityMetadataFetchSelection {
	budget = normalizeAntigravityScanBudget(budget)
	trajs = append([]antigravityTrajectory(nil), trajs...)
	sortAntigravityTrajectoriesNewestFirst(trajs)
	fetchLimit := budget.MetadataFetchLimit
	if fullScan {
		fetchLimit = len(trajs)
	}

	var uncached []antigravityTrajectory
	var cached []antigravityTrajectory
	for _, traj := range trajs {
		if _, ok := sourceCache[traj.CascadeID]; ok {
			cached = append(cached, traj)
		} else {
			uncached = append(uncached, traj)
		}
	}

	selection := antigravityMetadataFetchSelection{}
	appendCandidate := func(traj antigravityTrajectory) {
		if len(selection.Fetch) < fetchLimit {
			selection.Fetch = append(selection.Fetch, traj)
			return
		}
		if _, ok := sourceCache[traj.CascadeID]; ok {
			selection.StaleCached = append(selection.StaleCached, traj)
		} else {
			selection.SkipUncached = append(selection.SkipUncached, traj)
		}
	}
	for _, traj := range uncached {
		appendCandidate(traj)
	}
	for _, traj := range cached {
		appendCandidate(traj)
	}
	return selection
}

func sortedAntigravityCachedLocalIDs(sourceCache map[string]antigravityGMCacheEntry, selectedLocal, consumed map[string]bool) []string {
	ids := make([]string, 0)
	for cid := range sourceCache {
		if consumed[cid] || selectedLocal == nil || !selectedLocal[cid] {
			continue
		}
		ids = append(ids, cid)
	}
	sort.Slice(ids, func(i, j int) bool {
		ti := antigravityCacheEntrySortTime(sourceCache[ids[i]])
		tj := antigravityCacheEntrySortTime(sourceCache[ids[j]])
		if ti.Equal(tj) {
			return ids[i] < ids[j]
		}
		return ti.After(tj)
	})
	return ids
}

func antigravityCacheEntrySortTime(entry antigravityGMCacheEntry) time.Time {
	if t := parseAntigravityLastModifiedTime(entry.LastModifiedTime); !t.IsZero() {
		return t
	}
	var newest time.Time
	for _, e := range entry.Entries {
		if e.Timestamp.After(newest) {
			newest = e.Timestamp
		}
	}
	for _, e := range entry.Events {
		if e.Timestamp.After(newest) {
			newest = e.Timestamp
		}
	}
	return newest
}

// --- Metadata cache ---

// antigravityGMCache persists fetched metadata, partitioned by source
// (antigravity-ide or antigravity).
type antigravityGMCache struct {
	Version int                                           `json:"version"`
	Sources map[string]map[string]antigravityGMCacheEntry `json:"sources"` // source → cascadeId → entry
}

type antigravityGMCacheEntry struct {
	LastModifiedTime string         `json:"lastModifiedTime"`
	Entries          []TokenEntry   `json:"entries,omitempty"`
	Events           []SessionEvent `json:"events,omitempty"`
}

const antigravityGMCacheVersion = 1

func antigravityGMCachePath() string {
	return statePath("antigravity-gm-cache.json")
}

func loadAntigravityGMCache() *antigravityGMCache {
	path := antigravityGMCachePath()
	data, err := os.ReadFile(path)
	if err != nil {
		return &antigravityGMCache{Version: antigravityGMCacheVersion, Sources: make(map[string]map[string]antigravityGMCacheEntry)}
	}
	var cache antigravityGMCache
	if json.Unmarshal(data, &cache) != nil || cache.Version != antigravityGMCacheVersion || cache.Sources == nil {
		return &antigravityGMCache{Version: antigravityGMCacheVersion, Sources: make(map[string]map[string]antigravityGMCacheEntry)}
	}
	return &cache
}

func saveAntigravityGMCache(cache *antigravityGMCache) {
	path := antigravityGMCachePath()
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	data, err := json.Marshal(cache)
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ag-gm-cache-*.json")
	if err != nil {
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	_, _ = tmp.Write(data)
	_ = tmp.Chmod(0o600)
	_ = tmp.Close()
	_ = os.Rename(tmpPath, path)
}

// --- Concurrent fetching ---

// antigravityGMResult carries one concurrent RPC's outcome.
type antigravityGMResult struct {
	CascadeID string
	Entries   []TokenEntry
	Events    []SessionEvent
	Err       error
}

// --- Entry point ---

// Use one collector per source so RPC and SQLite never count the same requests.
func ParseAntigravityWithOptions(opts scanOptions) ([]*ParseResult, error) {
	if !antigravityRPCReportEnabled() {
		return parseAntigravityHub()
	}

	lsInstances := discoverAntigravityLSForReport()
	if len(lsInstances) == 0 {
		logf("  antigravity: no Language Server found (IDE not running?)")
		return parseAntigravityHub()
	}

	budget := antigravityBudgetFromEnv()
	cache := loadAntigravityGMCache()
	cacheChanged := false
	var results []*ParseResult

	for i := range lsInstances {
		ls := &lsInstances[i]
		r, changed, err := parseAntigravityFromLS(ls, cache, opts, budget)
		if err != nil {
			logf("  %s: %v", ls.Source, err)
			continue
		}
		if changed {
			cacheChanged = true
		}
		if r != nil && (hasParseResultData(r) || r.fullReportStored) {
			results = append(results, r)
		}
	}

	if cacheChanged {
		saveAntigravityGMCache(cache)
	}
	return results, nil
}

// parseAntigravityFromLS collects everything one server instance can report,
// using the cache and fetching concurrently.
func parseAntigravityFromLS(ls *antigravityLSInfo, cache *antigravityGMCache, opts scanOptions, budget antigravityScanBudget) (*ParseResult, bool, error) {
	if opts.FullReportStore != nil && opts.FullScan {
		fileSink, err := opts.FullReportStore.beginSyntheticResult(ls.Source, "@rpc/generator-metadata")
		if err != nil {
			return nil, false, err
		}
		result, changed, err := parseAntigravityFromLSWithSink(ls, cache, opts, budget, fileSink)
		if err != nil {
			if abortErr := fileSink.abort(); abortErr != nil {
				return nil, changed, fmt.Errorf("%w; additionally failed to delete partial staged rows: %v", err, abortErr)
			}
			return nil, changed, err
		}
		if err := fileSink.finish(nil); err != nil {
			if abortErr := fileSink.abort(); abortErr != nil {
				return nil, changed, fmt.Errorf("%w; additionally failed to delete partial staged rows: %v", err, abortErr)
			}
			return nil, changed, err
		}
		if err := opts.FullReportStore.finishSource(ls.Source); err != nil {
			return nil, changed, err
		}
		return result, changed, nil
	}
	return parseAntigravityFromLSWithSink(ls, cache, opts, budget, nil)
}

func parseAntigravityFromLSWithSink(ls *antigravityLSInfo, cache *antigravityGMCache, opts scanOptions, budget antigravityScanBudget, sink fullReportFileSink) (*ParseResult, bool, error) {
	budget = normalizeAntigravityScanBudget(budget)
	// Open this source's cache partition.
	sourceCache, ok := cache.Sources[ls.Source]
	if !ok {
		sourceCache = make(map[string]antigravityGMCacheEntry)
		cache.Sources[ls.Source] = sourceCache
	}

	// Only the active conversation is resident by default, so load the rest
	// of the budget first.
	localSelection := loadAntigravityTrajectoriesWithinBudget(ls, budget, opts.FullScan)

	trajectories, err := fetchAntigravityTrajectories(ls)
	if err != nil {
		return nil, false, fmt.Errorf("fetch trajectories: %w", err)
	}

	sessionTrajectories, skippedSessions := selectAntigravitySessionTrajectories(trajectories, budget, time.Now(), opts.FullScan)
	if skippedSessions > 0 {
		logf("  %s: session budget selected %d/%d trajectories (limit=%d); skipped %d",
			ls.Source, len(sessionTrajectories), len(trajectories), budget.SessionLimit, skippedSessions)
	}

	// Split the conversations into those the cache still answers for and
	// those that have to be refetched.
	var needFetch []antigravityTrajectory
	var allEntries []TokenEntry
	var allEvents []SessionEvent
	cacheHits := 0
	consumedCache := make(map[string]bool)
	changed := false

	for _, traj := range sessionTrajectories {
		cached, hasCached := sourceCache[traj.CascadeID]
		if hasCached && !opts.FullScan && cached.LastModifiedTime == traj.LastModifiedTime {
			// Cache hit: lastModifiedTime is unchanged.
			if err := collectAntigravityRows(sink, &allEntries, &allEvents, cached.Entries, cached.Events); err != nil {
				return nil, false, err
			}
			consumedCache[traj.CascadeID] = true
			cacheHits++
		} else {
			needFetch = append(needFetch, traj)
		}
	}

	fetchSelection := selectAntigravityMetadataFetches(needFetch, sourceCache, budget, opts.FullScan)
	needFetch = fetchSelection.Fetch
	for _, traj := range fetchSelection.StaleCached {
		cached := sourceCache[traj.CascadeID]
		if err := collectAntigravityRows(sink, &allEntries, &allEvents, cached.Entries, cached.Events); err != nil {
			return nil, false, err
		}
		consumedCache[traj.CascadeID] = true
	}
	if len(fetchSelection.StaleCached) > 0 || len(fetchSelection.SkipUncached) > 0 {
		logf("  %s: metadata fetch budget selected %d/%d refreshes (concurrency=%d, max_response=%s); reused stale cache=%d skipped_uncached=%d",
			ls.Source, len(fetchSelection.Fetch), len(fetchSelection.Fetch)+len(fetchSelection.StaleCached)+len(fetchSelection.SkipUncached), budget.MetadataConcurrency,
			antigravityFormatBytes(budget.MetadataResponseMaxBytes), len(fetchSelection.StaleCached), len(fetchSelection.SkipUncached))
	}

	// Refetch the stale ones concurrently.
	if len(needFetch) > 0 {
		results := fetchGMConcurrently(ls, needFetch, budget)
		for _, r := range results {
			if r.Err != nil {
				id := r.CascadeID
				if len(id) > 8 {
					id = id[:8]
				}
				logf("  %s: GM fetch error for %s: %v", ls.Source, id, r.Err)
				// On error keep whatever the cache already had.
				if cached, ok := sourceCache[r.CascadeID]; ok {
					if err := collectAntigravityRows(sink, &allEntries, &allEvents, cached.Entries, cached.Events); err != nil {
						return nil, false, err
					}
					consumedCache[r.CascadeID] = true
				}
				continue
			}
			if err := collectAntigravityRows(sink, &allEntries, &allEvents, r.Entries, r.Events); err != nil {
				return nil, false, err
			}
			// Restamp the cache entry with the trajectory's lastModifiedTime.
			for _, traj := range needFetch {
				if traj.CascadeID == r.CascadeID {
					sourceCache[traj.CascadeID] = antigravityGMCacheEntry{
						LastModifiedTime: traj.LastModifiedTime,
						Entries:          r.Entries,
						Events:           r.Events,
					}
					consumedCache[traj.CascadeID] = true
					break
				}
			}
			changed = true
		}
	}

	// Older local conversations the server did not list are served from cache
	// rather than forced back into memory.
	localCacheIDs := sortedAntigravityCachedLocalIDs(sourceCache, localSelection.Selected, consumedCache)
	for _, cid := range localCacheIDs {
		cached := sourceCache[cid]
		if err := collectAntigravityRows(sink, &allEntries, &allEvents, cached.Entries, cached.Events); err != nil {
			return nil, false, err
		}
		consumedCache[cid] = true
	}
	if len(localCacheIDs) > 0 {
		logf("  %s: reused %d cached local conversations outside current LS response", ls.Source, len(localCacheIDs))
	}

	// Forget conversations that no longer exist locally.
	activeCascades := make(map[string]bool, len(trajectories))
	for _, traj := range trajectories {
		activeCascades[traj.CascadeID] = true
	}
	for cid := range sourceCache {
		if localSelection.Discovered != nil && !localSelection.Discovered[cid] && !activeCascades[cid] {
			delete(sourceCache, cid)
			changed = true
		}
	}

	if cacheHits > 0 {
		logf("  %s: reused %d fresh cached conversations", ls.Source, cacheHits)
	}

	if sink != nil {
		return &ParseResult{
			fullReportStored: true,
			fullReportSource: ls.Source,
		}, changed, nil
	}
	return &ParseResult{
		Entries: allEntries,
		Events:  allEvents,
	}, changed, nil
}

func collectAntigravityRows(sink fullReportFileSink, allEntries *[]TokenEntry, allEvents *[]SessionEvent, entries []TokenEntry, events []SessionEvent) error {
	if sink == nil {
		*allEntries = append(*allEntries, entries...)
		*allEvents = append(*allEvents, events...)
		return nil
	}
	for _, entry := range entries {
		if err := sink.AddEntry(entry); err != nil {
			return err
		}
	}
	for _, event := range events {
		if err := sink.AddEvent(event); err != nil {
			return err
		}
	}
	return nil
}

// fetchGMConcurrently reads metadata for many conversations at once.
func fetchGMConcurrently(ls *antigravityLSInfo, trajs []antigravityTrajectory, budget antigravityScanBudget) []antigravityGMResult {
	budget = normalizeAntigravityScanBudget(budget)
	results := make([]antigravityGMResult, len(trajs))

	// A buffered channel is enough of a worker pool here.
	sem := make(chan struct{}, budget.MetadataConcurrency)
	done := make(chan int, len(trajs))

	for i, traj := range trajs {
		sem <- struct{}{} // take a slot
		go func(idx int, t antigravityTrajectory) {
			defer func() { <-sem; done <- idx }()

			gmEntries, err := fetchAntigravityGMMetadata(ls, t.CascadeID, budget.MetadataResponseMaxBytes)
			if err != nil {
				results[idx] = antigravityGMResult{CascadeID: t.CascadeID, Err: err}
				return
			}

			var entries []TokenEntry
			var events []SessionEvent
			var firstTS, lastTS time.Time

			for _, gm := range gmEntries {
				entry := parseAntigravityGMEntry(gm, ls.Source, t.Project)
				if entry == nil {
					continue
				}
				entries = append(entries, *entry)
				if firstTS.IsZero() || entry.Timestamp.Before(firstTS) {
					firstTS = entry.Timestamp
				}
				if entry.Timestamp.After(lastTS) {
					lastTS = entry.Timestamp
				}
			}

			if !firstTS.IsZero() {
				events = append(events, SessionEvent{
					SessionID: t.CascadeID, Source: ls.Source, Project: t.Project,
					Timestamp: firstTS, Role: "user",
					Synthetic: true,
					EventID:   ls.Source + ":rpc:" + t.CascadeID + ":first",
				})
			}
			if !lastTS.IsZero() && lastTS != firstTS {
				events = append(events, SessionEvent{
					SessionID: t.CascadeID, Source: ls.Source, Project: t.Project,
					Timestamp: lastTS, Role: "assistant",
					EventID: ls.Source + ":rpc:" + t.CascadeID + ":last",
				})
			}

			results[idx] = antigravityGMResult{CascadeID: t.CascadeID, Entries: entries, Events: events}
		}(i, traj)
	}

	// Wait for the batch.
	for range trajs {
		<-done
	}

	return results
}

func sortAntigravityTrajectoriesNewestFirst(trajs []antigravityTrajectory) {
	sort.Slice(trajs, func(i, j int) bool {
		ti := parseAntigravityLastModifiedTime(trajs[i].LastModifiedTime)
		tj := parseAntigravityLastModifiedTime(trajs[j].LastModifiedTime)
		if ti.Equal(tj) {
			return trajs[i].CascadeID < trajs[j].CascadeID
		}
		return ti.After(tj)
	})
}

func parseAntigravityLastModifiedTime(raw string) time.Time {
	if raw == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err == nil {
		return t
	}
	return time.Time{}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ─── GM Entry → TokenEntry ───────────────────────────────────────────────────

func parseAntigravityGMEntry(gm map[string]interface{}, source, project string) *TokenEntry {
	cm, _ := gm["chatModel"].(map[string]interface{})
	if cm == nil {
		return nil
	}
	usage, _ := cm["usage"].(map[string]interface{})
	if usage == nil {
		return nil
	}

	inputTokens := antigravityParseInt64(usage["inputTokens"])
	outputTokens := antigravityParseInt64(usage["outputTokens"])
	thinkingTokens := antigravityParseInt64(usage["thinkingOutputTokens"])
	cacheReadTokens := antigravityParseInt64(usage["cacheReadTokens"])

	if inputTokens+outputTokens == 0 {
		return nil
	}

	// Resolve model: responseModel > model placeholder > "unknown"
	model, _ := cm["responseModel"].(string)
	if model == "" {
		model, _ = cm["model"].(string)
	}
	if resolved, ok := antigravityModelNames[model]; ok {
		model = resolved
	}
	if model == "" {
		model = "unknown"
	}

	executionID, _ := gm["executionId"].(string)

	var ts time.Time
	if csm, ok := cm["chatStartMetadata"].(map[string]interface{}); ok {
		if createdAt, ok := csm["createdAt"].(string); ok && createdAt != "" {
			if t, err := time.Parse(time.RFC3339Nano, createdAt); err == nil {
				ts = t
			}
		}
	}
	if ts.IsZero() {
		// A row with no timestamp is only safe to keep when it has a stable
		// executionID.
		//
		// Without one the dedup key falls back to contentDedupKey, which
		// includes the timestamp. Substituting time.Now() would then land the
		// same row in a different bucket on every scan, so it would be counted
		// again each time. With an executionID the key is source:exec:<id> and
		// stays stable, so the substitution is harmless and keeping the row
		// preserves history that would otherwise be dropped.
		if executionID == "" {
			return nil
		}
		ts = time.Now().UTC()
	}

	// Separate thinking from output (output may include thinking tokens)
	normalizedOutput := outputTokens - thinkingTokens
	if normalizedOutput < 0 {
		normalizedOutput = outputTokens
		thinkingTokens = 0
	}

	dedupKey := ""
	if executionID != "" {
		dedupKey = source + ":exec:" + executionID
	} else {
		dedupKey = contentDedupKey(source, ts, model, inputTokens, normalizedOutput, cacheReadTokens, thinkingTokens)
	}

	return &TokenEntry{
		Source:                source,
		Model:                 model,
		Project:               project,
		Timestamp:             ts,
		InputTokens:           inputTokens,
		OutputTokens:          normalizedOutput,
		CachedInputTokens:     cacheReadTokens,
		ReasoningOutputTokens: thinkingTokens,
		DedupKey:              dedupKey,
	}
}

func antigravityParseInt64(v interface{}) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case string:
		i, _ := strconv.ParseInt(n, 10, 64)
		return i
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}
