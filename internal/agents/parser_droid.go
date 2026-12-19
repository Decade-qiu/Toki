package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const droidSource = "droid"

func droidSessionsDir(home string) string {
	if raw := strings.TrimSpace(os.Getenv("DROID_SESSIONS_DIR")); raw != "" {
		return expandHomePath(raw, home)
	}
	return filepath.Join(home, ".factory", "sessions")
}

func ParseDroidWithOptions(opts scanOptions) (*ParseResult, error) {
	home, _ := os.UserHomeDir()
	sessionsDir := droidSessionsDir(home)
	if opts.FullReportStore != nil && opts.FullScan {
		return parseDroidToFullReportStore(sessionsDir, opts)
	}

	ctx := contextForScan(opts)
	var snapshots []droidSessionSnapshot
	var events []SessionEvent
	for _, settingsPath := range droidSessionSettingsFiles(sessionsDir) {
		snapshot, sessionEvents, err := parseDroidSessionSnapshot(settingsPath, sessionsDir)
		if err != nil {
			continue
		}
		snapshots = append(snapshots, snapshot)
		events = append(events, sessionEvents...)
	}

	entries, err := reconcileDroidUsageSnapshots(ctx, snapshots)
	if err != nil {
		return nil, err
	}
	entries = dedupeTokenEntriesByKey(entries)
	return &ParseResult{Entries: entries, Events: events}, nil
}

func parseDroidToFullReportStore(sessionsDir string, opts scanOptions) (*ParseResult, error) {
	store := opts.FullReportStore
	if store == nil {
		return nil, errors.New("full report store is unavailable")
	}
	ctx := contextForScan(opts)
	parsed := 0
	var snapshots []droidSessionSnapshot
	for _, settingsPath := range droidSessionSettingsFiles(sessionsDir) {
		if err := checkContext(ctx); err != nil {
			return nil, err
		}
		info, err := os.Stat(settingsPath)
		if err != nil || info.IsDir() {
			continue
		}
		sink, err := store.beginFileWithContext(ctx, droidSource, settingsPath, info)
		if err != nil {
			return nil, fmt.Errorf("droid: begin full report file %s: %w", settingsPath, err)
		}
		snapshot, err := parseDroidSessionSnapshotToSinkContext(ctx, settingsPath, sessionsDir, sink)
		if err != nil {
			if abortErr := sink.abort(); abortErr != nil {
				return nil, fmt.Errorf("droid: parse session %s: %w; additionally failed to delete partial staged rows: %v", settingsPath, err, abortErr)
			}
			return nil, fmt.Errorf("droid: parse session %s: %w", settingsPath, err)
		}
		if err := sink.finish(nil); err != nil {
			if abortErr := sink.abort(); abortErr != nil {
				return nil, fmt.Errorf("droid: finish full report file %s: %w; additionally failed to delete partial staged rows: %v", settingsPath, err, abortErr)
			}
			return nil, fmt.Errorf("droid: finish full report file %s: %w", settingsPath, err)
		}
		snapshots = append(snapshots, snapshot)
		parsed++
	}
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	entries, err := reconcileDroidUsageSnapshots(ctx, snapshots)
	if err != nil {
		return nil, err
	}
	tokenSink, err := store.beginSyntheticResultWithContext(ctx, droidSource, "@droid/usage-ledger")
	if err != nil {
		return nil, fmt.Errorf("droid: begin usage ledger full report: %w", err)
	}
	for _, entry := range entries {
		if err := tokenSink.AddEntry(entry); err != nil {
			if abortErr := tokenSink.abort(); abortErr != nil {
				return nil, fmt.Errorf("droid: write usage ledger full report: %w; additionally failed to delete partial staged rows: %v", err, abortErr)
			}
			return nil, fmt.Errorf("droid: write usage ledger full report: %w", err)
		}
	}
	if err := tokenSink.finish(nil); err != nil {
		if abortErr := tokenSink.abort(); abortErr != nil {
			return nil, fmt.Errorf("droid: finish usage ledger full report: %w; additionally failed to delete partial staged rows: %v", err, abortErr)
		}
		return nil, fmt.Errorf("droid: finish usage ledger full report: %w", err)
	}
	if err := store.finishSource(droidSource); err != nil {
		return nil, fmt.Errorf("droid: finish full report source: %w", err)
	}
	logf("  %-14s full report session files: parsed=%d buckets=%d", droidSource, parsed, len(entries))
	return &ParseResult{fullReportStored: true, fullReportSource: droidSource}, nil
}

type droidSessionSettings struct {
	Model                 string          `json:"model"`
	ProviderLockTimestamp string          `json:"providerLockTimestamp"`
	TokenUsage            droidTokenUsage `json:"tokenUsage"`
}

type droidTokenUsage struct {
	InputTokens         int64 `json:"inputTokens"`
	OutputTokens        int64 `json:"outputTokens"`
	CacheCreationTokens int64 `json:"cacheCreationTokens"`
	CacheReadTokens     int64 `json:"cacheReadTokens"`
	ThinkingTokens      int64 `json:"thinkingTokens"`
}

type droidLogEntry struct {
	Type      string        `json:"type"`
	ID        string        `json:"id"`
	Timestamp string        `json:"timestamp"`
	CWD       string        `json:"cwd"`
	Message   *droidMessage `json:"message"`
}

type droidMessage struct {
	Role    string          `json:"role"`
	ModelID string          `json:"modelId"`
	Content json.RawMessage `json:"content"`
}

type droidContentBlock struct {
	Type  string                 `json:"type"`
	Name  string                 `json:"name"`
	Text  string                 `json:"text"`
	Input map[string]interface{} `json:"input"`
}

type droidSessionLogInfo struct {
	SessionID               string
	Project                 string
	TokenAnchor             time.Time
	LatestActivity          time.Time
	LatestAssistantActivity time.Time
	Model                   string
	Skills                  []string
	SkillCounts             map[string]int
	Events                  []SessionEvent
}

func droidSessionSettingsFiles(sessionsDir string) []string {
	var files []string
	filepath.Walk(sessionsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		if strings.HasSuffix(path, ".settings.json") {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func parseDroidSessionSnapshot(settingsPath, sessionsDir string) (droidSessionSnapshot, []SessionEvent, error) {
	snapshot, info, err := parseDroidSessionSnapshotWithEmitContext(context.Background(), settingsPath, sessionsDir, nil, true)
	return snapshot, info.Events, err
}

func parseDroidSessionSnapshotToSinkContext(ctx context.Context, settingsPath, sessionsDir string, sink fullReportFileSink) (droidSessionSnapshot, error) {
	snapshot, _, err := parseDroidSessionSnapshotWithEmitContext(ctx, settingsPath, sessionsDir, sink.AddEvent, false)
	return snapshot, err
}

func parseDroidSessionSnapshotWithEmitContext(
	ctx context.Context,
	settingsPath string,
	sessionsDir string,
	emitEvent func(SessionEvent) error,
	keepEvents bool,
) (droidSessionSnapshot, droidSessionLogInfo, error) {
	settings, settingsInfo, err := readStableDroidSessionSettings(settingsPath)
	if err != nil {
		return droidSessionSnapshot{}, droidSessionLogInfo{}, err
	}
	sessionID := droidSessionIDFromSettingsPath(settingsPath)
	info := droidSessionLogInfo{
		SessionID:   sessionID,
		Project:     droidProjectFromSessionPath(settingsPath, sessionsDir),
		SkillCounts: map[string]int{},
	}
	jsonlPath := strings.TrimSuffix(settingsPath, ".settings.json") + ".jsonl"
	if fileExists(jsonlPath) {
		parsed, err := parseDroidJSONLFileWithEmitContext(ctx, jsonlPath, info, emitEvent, keepEvents)
		if err != nil {
			return droidSessionSnapshot{}, info, err
		}
		info = parsed
	}
	snapshot := droidSessionSnapshotFromSettings(settings, settingsInfo, info)
	return snapshot, info, nil
}

func readStableDroidSessionSettings(path string) (droidSessionSettings, os.FileInfo, error) {
	var settings droidSessionSettings
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		before, err := os.Stat(path)
		if err != nil {
			return settings, nil, err
		}
		settings, err = readDroidSessionSettings(path)
		if err != nil {
			lastErr = err
			continue
		}
		after, err := os.Stat(path)
		if err != nil {
			return settings, nil, err
		}
		if before.Size() == after.Size() && before.ModTime().Equal(after.ModTime()) {
			return settings, after, nil
		}
		lastErr = errors.New("file metadata changed")
	}
	return settings, nil, fmt.Errorf("droid: settings were not stable while reading %s: %w", path, lastErr)
}

func readDroidSessionSettings(path string) (droidSessionSettings, error) {
	var settings droidSessionSettings
	data, err := os.ReadFile(path)
	if err != nil {
		return settings, err
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return settings, err
	}
	return settings, nil
}

func parseDroidJSONLFileWithEmitContext(ctx context.Context, path string, info droidSessionLogInfo, emitEvent func(SessionEvent) error, keepEvents bool) (droidSessionLogInfo, error) {
	var emitErr error
	err := forEachJSONLLineContext(ctx, path, func(line []byte) {
		if emitErr != nil {
			return
		}
		var obj droidLogEntry
		if json.Unmarshal(line, &obj) != nil {
			return
		}

		switch obj.Type {
		case "session_start":
			if obj.ID != "" {
				info.SessionID = obj.ID
			}
			if p := projectNameFromCWD(obj.CWD); p != "" {
				info.Project = p
			}
			return
		case "message":
		default:
			return
		}
		if obj.Message == nil || droidIsContextMessage(obj.ID) {
			return
		}
		ts, ok := parseDroidTimestamp(obj.Timestamp)
		if !ok {
			return
		}

		switch obj.Message.Role {
		case "user":
			if !droidMessageHasUserInput(obj.Message.Content) {
				return
			}
			info.observeActivity(ts, false)
			event := SessionEvent{
				SessionID: info.SessionID,
				Source:    droidSource,
				Project:   info.Project,
				Timestamp: ts,
				Role:      "user",
				EventID:   obj.ID,
			}
			if emitEvent != nil {
				emitErr = emitEvent(event)
			}
			if emitErr == nil && keepEvents {
				info.Events = append(info.Events, event)
			}
		case "assistant":
			if info.Model == "" {
				info.Model = droidNormalizeSettingsModel(obj.Message.ModelID)
			}
			info.observeActivity(ts, true)
			skills, skillCounts := droidMessageSkills(obj.Message.Content)
			info.Skills = mergeSkills(info.Skills, skills)
			info.SkillCounts = mergeSkillCounts(info.SkillCounts, skillCounts)
			event := SessionEvent{
				SessionID:          info.SessionID,
				Source:             droidSource,
				Project:            info.Project,
				Skills:             skills,
				Timestamp:          ts,
				Role:               "assistant",
				EventID:            obj.ID,
				AutonomousActivity: true,
			}
			if emitEvent != nil {
				emitErr = emitEvent(event)
			}
			if emitErr == nil && keepEvents {
				info.Events = append(info.Events, event)
			}
		}
	})
	if err != nil {
		return info, err
	}
	if emitErr != nil {
		return info, emitErr
	}
	return info, err
}

func (info *droidSessionLogInfo) observeActivity(timestamp time.Time, assistant bool) {
	if info.TokenAnchor.IsZero() || timestamp.Before(info.TokenAnchor) {
		info.TokenAnchor = timestamp
	}
	if timestamp.After(info.LatestActivity) {
		info.LatestActivity = timestamp
	}
	if assistant && timestamp.After(info.LatestAssistantActivity) {
		info.LatestAssistantActivity = timestamp
	}
}

func droidSessionSnapshotFromSettings(settings droidSessionSettings, settingsInfo os.FileInfo, info droidSessionLogInfo) droidSessionSnapshot {
	usage := settings.TokenUsage
	input := max(0, usage.InputTokens)
	// Factory Droid's .settings.json reports outputTokens and thinkingTokens as
	// separate, disjoint counters (totalTokens == input+output+cacheRead+cacheCreate+thinking).
	output := max(0, usage.OutputTokens)
	cacheRead := max(0, usage.CacheReadTokens)
	cacheCreate := max(0, usage.CacheCreationTokens)
	reasoning := max(0, usage.ThinkingTokens)

	model := strings.TrimSpace(info.Model)
	if model == "" {
		model = droidNormalizeSettingsModel(settings.Model)
	}
	if model == "" {
		model = "unknown"
	}

	var settingsModTime time.Time
	if settingsInfo != nil {
		settingsModTime = settingsInfo.ModTime()
	}

	firstActivity := info.TokenAnchor
	providerLockTimestamp, _ := parseDroidTimestamp(settings.ProviderLockTimestamp)
	if firstActivity.IsZero() {
		firstActivity = providerLockTimestamp
	}
	if firstActivity.IsZero() {
		firstActivity = settingsModTime
	}
	latestActivity := info.LatestAssistantActivity
	if latestActivity.IsZero() {
		latestActivity = info.LatestActivity
	}
	if latestActivity.IsZero() {
		latestActivity = providerLockTimestamp
	}
	if latestActivity.IsZero() {
		latestActivity = settingsModTime
	}

	return droidSessionSnapshot{
		SessionID:      info.SessionID,
		Model:          model,
		Project:        info.Project,
		FirstActivity:  firstActivity,
		LatestActivity: latestActivity,
		ObservedAt:     laterTime(settingsModTime, latestActivity),
		Usage: droidUsageCounters{
			Input:         input,
			Output:        output,
			CacheRead:     cacheRead,
			CacheCreation: cacheCreate,
			Reasoning:     reasoning,
		},
		SkillCounts: mergeSkillCounts(nil, info.SkillCounts),
	}
}

func reconcileDroidUsageSnapshots(ctx context.Context, snapshots []droidSessionSnapshot) ([]TokenEntry, error) {
	ledger, err := openDroidUsageLedger(ctx)
	if err != nil {
		return nil, err
	}
	defer ledger.close()
	return ledger.reconcile(ctx, snapshots)
}

func droidSessionIDFromSettingsPath(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, ".settings.json")
}

func droidProjectFromSessionPath(path, sessionsDir string) string {
	rel, err := filepath.Rel(sessionsDir, filepath.Dir(path))
	if err != nil {
		return "unknown"
	}
	base := filepath.Base(rel)
	parts := filterEmpty(strings.Split(base, "-"))
	if len(parts) == 0 {
		return "unknown"
	}
	return parts[len(parts)-1]
}

func parseDroidTimestamp(value string) (time.Time, bool) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, false
	}
	ts, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, false
	}
	return ts, true
}

func droidIsContextMessage(id string) bool {
	return strings.HasPrefix(id, "context-")
}

func droidContentBlocks(raw json.RawMessage) []droidContentBlock {
	var blocks []droidContentBlock
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil
	}
	return blocks
}

func droidMessageHasUserInput(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return false
	}
	if strings.HasPrefix(trimmed, `"`) {
		var text string
		return json.Unmarshal(raw, &text) == nil && strings.TrimSpace(text) != ""
	}
	blocks := droidContentBlocks(raw)
	for _, block := range blocks {
		if block.Type == "tool_result" {
			continue
		}
		if block.Type != "text" || strings.TrimSpace(block.Text) != "" {
			return true
		}
	}
	return false
}

func droidMessageSkills(raw json.RawMessage) ([]string, map[string]int) {
	counts := map[string]int{}
	var skills []string
	for _, block := range droidContentBlocks(raw) {
		if block.Type != "tool_use" || block.Name != "Skill" || block.Input == nil {
			continue
		}
		for _, skill := range skillValues(block.Input["skill"]) {
			skill = strings.TrimSpace(skill)
			if skill == "" {
				continue
			}
			skills = mergeSkills(skills, []string{skill})
			counts[skill]++
		}
	}
	return skills, counts
}

func droidNormalizeSettingsModel(model string) string {
	model = strings.TrimSpace(model)
	custom := strings.HasPrefix(model, "custom:")
	if custom {
		model = strings.TrimSpace(strings.TrimPrefix(model, "custom:"))
	}
	if model == "" {
		return ""
	}
	if custom {
		if idx := strings.LastIndex(model, "-"); idx > 0 && droidAllDigits(model[idx+1:]) {
			model = strings.TrimSpace(model[:idx])
		}
	}
	// Strip provider tags like "Claude-Sonnet-4-[Anthropic]" -> "Claude-Sonnet-4".
	if openIdx := strings.LastIndex(model, "["); openIdx > 0 && strings.HasSuffix(model, "]") {
		model = strings.TrimRight(strings.TrimSpace(model[:openIdx]), "- ")
	}
	return model
}

func droidAllDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
