package agents

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"google.golang.org/protobuf/encoding/protowire"
)

func TestGeminiCLIFixes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GEMINI_CLI_HOME", filepath.Join(home, "custom-gemini"))
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")

	root := filepath.Join(home, "custom-gemini")
	chatsDir := filepath.Join(root, "tmp", "my-slug", "chats")
	if err := os.MkdirAll(chatsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// projects.json mapping slug -> real repo name
	if err := os.WriteFile(filepath.Join(root, "projects.json"), []byte(`{"projects":{"/work/decade-oss":"my-slug"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// Session using Gemini CLI's actual `"type": "user" | "gemini"` schema where
	// `thoughts` (800) > `output` (200) and `tool` (50) is additive.
	sessionJSON := `{
		"sessionId": "gem-sess-1",
		"messages": [
			{"id":"m1","type":"user","timestamp":"2026-06-01T10:00:00Z"},
			{"id":"m2","type":"gemini","model":"gemini-2.5-pro","timestamp":"2026-06-01T10:00:05Z",
			 "tokens":{"input":1000,"output":200,"cached":600,"thoughts":800,"tool":50,"total":2050}}
		]
	}`
	if err := os.WriteFile(filepath.Join(chatsDir, "session-001.json"), []byte(sessionJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	opts := scanOptions{scanCachePathOverride: filepath.Join(home, "cache.db")}
	res, err := ParseGeminiCLIWithOptions(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d: %+v", len(res.Entries), res.Entries)
	}
	e := res.Entries[0]
	// uncached = (1000 - 600) + 50 tool = 450; output stays 200 (NOT clamped to 0!)
	if e.InputTokens != 450 || e.OutputTokens != 200 || e.CachedInputTokens != 600 || e.ReasoningOutputTokens != 800 {
		t.Fatalf("unexpected gemini tokens: %+v", e)
	}
	if e.Project != "decade-oss" {
		t.Fatalf("project = %q, want decade-oss", e.Project)
	}
	sessions := ExtractSessions(res.Events, "gemini-cli")
	if len(sessions) != 1 || sessions[0].UserMessageCount != 1 || sessions[0].MessageCount != 2 {
		t.Fatalf("unexpected gemini sessions: %+v", sessions)
	}
}

func TestZedPlainJSONCacheCreationAndResumeAnchoring(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")
	prevStateRoot := statePaths.root
	statePaths.root = dir
	t.Cleanup(func() { statePaths.root = prevStateRoot })

	dbPath := filepath.Join(dir, "threads.db")
	t.Setenv("DECADE_COLLECTOR_ZED_THREADS_DB", dbPath)

	db, err := sql.Open(sqliteDriver, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE threads (
		id TEXT PRIMARY KEY,
		summary TEXT,
		updated_at TEXT,
		data_type TEXT,
		data BLOB,
		folder_paths TEXT,
		created_at TEXT
	)`); err != nil {
		t.Fatal(err)
	}

	day1 := "2026-06-01T10:00:00Z"
	day2 := "2026-06-03T15:00:00Z"
	blob1 := `{"title":"t1","model":{"provider":"anthropic","model":"claude-sonnet-4-5"},"request_token_usage":{"req-1":{"input_tokens":100,"output_tokens":50,"cache_read_input_tokens":300,"cache_creation_input_tokens":40}}}`
	if _, err := db.Exec(`INSERT INTO threads VALUES ('th-1','s1',?,'json',?,'/work/app',?)`, day1, []byte(blob1), day1); err != nil {
		t.Fatal(err)
	}

	opts := scanOptions{scanCachePathOverride: filepath.Join(dir, "cache.db")}
	res1, err := ParseZedWithOptions(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res1.Entries) != 1 {
		t.Fatalf("expected 1 zed entry, got %+v", res1.Entries)
	}
	if res1.Entries[0].CacheCreationInputTokens != 40 || res1.Entries[0].Timestamp.UTC().Format(time.RFC3339) != day1 {
		t.Fatalf("unexpected day1 zed entry: %+v", res1.Entries[0])
	}

	// Simulate resuming thread th-1 two days later with a new request req-2.
	blob2 := `{"title":"t1","model":{"provider":"anthropic","model":"claude-sonnet-4-5"},"request_token_usage":{"req-1":{"input_tokens":100,"output_tokens":50,"cache_read_input_tokens":300,"cache_creation_input_tokens":40},"req-2":{"input_tokens":200,"output_tokens":80,"cache_read_input_tokens":500,"cache_creation_input_tokens":10}}}`
	if _, err := db.Exec(`UPDATE threads SET updated_at=?, data=? WHERE id='th-1'`, day2, []byte(blob2)); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	res2, err := ParseZedWithOptions(scanOptions{FullScan: true, scanCachePathOverride: filepath.Join(dir, "cache.db")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res2.Entries) != 2 {
		t.Fatalf("expected 2 zed entries after resume, got %+v", res2.Entries)
	}
	byIn := map[int64]TokenEntry{}
	for _, e := range res2.Entries {
		byIn[e.InputTokens] = e
	}
	if byIn[100].Timestamp.UTC().Format(time.RFC3339) != day1 {
		t.Fatalf("req-1 shifted timestamp on resume: got %s, want %s", byIn[100].Timestamp.UTC().Format(time.RFC3339), day1)
	}
	if byIn[200].Timestamp.UTC().Format(time.RFC3339) != day2 {
		t.Fatalf("req-2 timestamp = %s, want %s", byIn[200].Timestamp.UTC().Format(time.RFC3339), day2)
	}
}

func TestCacheWriteClassificationAcrossParsers(t *testing.T) {
	// 1. OpenClaw: cacheWrite goes to CacheCreationInputTokens, NOT CachedInputTokens.
	ocLine := openClawLine{
		Type:      "message",
		ID:        "oc-1",
		Timestamp: "2026-06-01T10:00:00Z",
		Message: &openClawMessage{
			Role:  "assistant",
			Model: "claude-sonnet-4-5",
			Usage: map[string]interface{}{
				"input":       float64(100),
				"output":      float64(80),
				"cacheRead":   float64(500),
				"cacheWrite":  float64(250),
				"reasoning":   float64(20),
				"totalTokens": float64(930),
			},
		},
	}
	_, _, ocEntry, ok := openClawLineRecords(ocLine, "s1", "proj")
	if !ok {
		t.Fatal("expected openclaw entry")
	}
	if ocEntry.InputTokens != 100 || ocEntry.OutputTokens != 60 || ocEntry.ReasoningOutputTokens != 20 ||
		ocEntry.CachedInputTokens != 500 || ocEntry.CacheCreationInputTokens != 250 {
		t.Fatalf("unexpected openclaw entry: %+v", ocEntry)
	}

	// 2. OpenCode: cache.write goes to CacheCreationInputTokens, NOT InputTokens.
	ocTokens := openCodeTokens{Input: 100, Output: 50, Reasoning: 10}
	ocTokens.Cache.Read = 400
	ocTokens.Cache.Write = 200
	entry, ok := openCodeTokenEntry("opencode", ocTokens, "claude-sonnet-4-5", "proj", time.Now().UTC(), "msg-1")
	if !ok || entry.InputTokens != 100 || entry.CachedInputTokens != 400 || entry.CacheCreationInputTokens != 200 {
		t.Fatalf("unexpected opencode entry: %+v", entry)
	}

	// 3. Hermes Agent SQLite: cache_write_tokens -> CacheCreationInputTokens.
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "state.db")
	db, err := sql.Open(sqliteDriver, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE sessions (id TEXT, model TEXT, source TEXT, started_at REAL, input_tokens INT, output_tokens INT, cache_read_tokens INT, cache_write_tokens INT, reasoning_tokens INT);
		CREATE TABLE messages (session_id TEXT, role TEXT, timestamp REAL);
		INSERT INTO sessions VALUES ('h1','claude-sonnet-4-5','cli',1780300800,100,60,300,150,25);
	`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	t.Setenv("DECADE_COLLECTOR_HERMES_DB", dbPath)
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")
	hRes, err := ParseHermesAgentWithOptions(scanOptions{scanCachePathOverride: filepath.Join(dir, "cache.db")})
	if err != nil || len(hRes.Entries) != 1 {
		t.Fatalf("hermes parse failed: %v %+v", err, hRes)
	}
	if hRes.Entries[0].CachedInputTokens != 300 || hRes.Entries[0].CacheCreationInputTokens != 150 {
		t.Fatalf("unexpected hermes cache split: %+v", hRes.Entries[0])
	}
}

func TestCursorMergeNoDoubleCountAndCSVFilter(t *testing.T) {
	csvText := "Date,Kind,Model,Input (w/ Cache Write),Input (w/o Cache Write),Cache Read,Output Tokens,Cost\n" +
		"2026-06-01T10:05:00Z,Included,claude-sonnet-4-5,100,50,400,60,$0.05\n" +
		"2026-06-01T10:10:00Z,\"Errored, Not Charged\",claude-sonnet-4-5,999,999,999,999,$0.00\n"
	csvEntries := parseCursorCSV(csvText)
	if len(csvEntries) != 1 {
		t.Fatalf("expected errored row skipped, got %d entries: %+v", len(csvEntries), csvEntries)
	}

	tsCovered, _ := time.Parse(time.RFC3339, "2026-06-01T10:12:00Z")
	tsUncovered, _ := time.Parse(time.RFC3339, "2026-06-01T11:05:00Z")
	hooksRes := &ParseResult{
		Entries: []TokenEntry{
			{Source: "cursor", Model: "claude-sonnet-4-5", Project: "app", Timestamp: tsCovered, InputTokens: 50, OutputTokens: 60},
			{Source: "cursor", Model: "claude-sonnet-4-5", Project: "app", Timestamp: tsUncovered, InputTokens: 70, OutputTokens: 30},
		},
		Events: []SessionEvent{
			{SessionID: "s1", Source: "cursor", Project: "app", Timestamp: tsCovered, Role: "assistant"},
		},
	}
	merged := mergeCursorResultsWithHooks(&ParseResult{Entries: csvEntries}, &ParseResult{}, hooksRes)
	// Covered bucket (10:00) comes only from CSV; uncovered bucket (11:00) comes from Hooks.
	if len(merged.Entries) != 2 {
		t.Fatalf("expected 2 non-overlapping cursor entries, got %d: %+v", len(merged.Entries), merged.Entries)
	}
	if len(merged.Events) != 1 {
		t.Fatalf("expected hook events preserved, got %d", len(merged.Events))
	}

	// Verify aggregateCursorResults preserves local hooks when CSV is unavailable.
	agg := newUsageScanAggregator([]scanJob{
		{name: "cursor-csv"},
		{name: "cursor-workspaces"},
		{name: "cursor-hooks"},
	}, time.Now().Add(-time.Hour), time.Now())
	_ = agg.consume(scanJobCompletion{index: 0, result: scanJobResult{name: "cursor-csv", err: errCursorSourceUnavailable}})
	_ = agg.consume(scanJobCompletion{index: 1, result: scanJobResult{name: "cursor-workspaces", result: &ParseResult{}}})
	_ = agg.consume(scanJobCompletion{index: 2, result: scanJobResult{name: "cursor-hooks", result: hooksRes}})
	out, err := agg.finish()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.buckets) != 2 {
		t.Fatalf("expected local hooks buckets preserved when CSV unavailable, got %+v", out.buckets)
	}
}

func TestCodexCumulativeTotalFallbackDelta(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rollout-legacy.jsonl")
	// Three token_count events WITHOUT last_token_usage: turn 1 (100/40), duplicate status snapshot (100/40), turn 2 cumulative (250/90 -> delta 150/50).
	content := `{"type":"session_meta","timestamp":"2026-06-01T10:00:00Z","payload":{"id":"s1","cwd":"/work/decade"}}
{"type":"turn_context","timestamp":"2026-06-01T10:00:01Z","payload":{"model":"gpt-5.4"}}
{"type":"event_msg","timestamp":"2026-06-01T10:00:02Z","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100,"cached_input_tokens":20,"output_tokens":40,"reasoning_output_tokens":10,"total_tokens":140}}}}
{"type":"event_msg","timestamp":"2026-06-01T10:00:03Z","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100,"cached_input_tokens":20,"output_tokens":40,"reasoning_output_tokens":10,"total_tokens":140}}}}
{"type":"event_msg","timestamp":"2026-06-01T10:01:00Z","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":250,"cached_input_tokens":70,"output_tokens":90,"reasoning_output_tokens":25,"total_tokens":340}}}}
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := parseCodexFileFrom(path, 0, nil, "codex", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 2 {
		t.Fatalf("expected 2 delta entries (duplicate skipped), got %d: %+v", len(res.Entries), res.Entries)
	}
	var sumIn, sumCached, sumOut, sumReason int64
	for _, e := range res.Entries {
		sumIn += e.InputTokens
		sumCached += e.CachedInputTokens
		sumOut += e.OutputTokens
		sumReason += e.ReasoningOutputTokens
	}
	// Total must equal cumulative 250 input (180 uncached + 70 cached) and 90 output (65 visible + 25 reasoning).
	if sumIn != 180 || sumCached != 70 || sumOut != 65 || sumReason != 25 {
		t.Fatalf("delta totals mismatch: in=%d cached=%d out=%d reason=%d", sumIn, sumCached, sumOut, sumReason)
	}
}

func TestClaudeCodeEphemeral1hCWDAndSyntheticFilter(t *testing.T) {
	dir := t.TempDir()
	projDir := filepath.Join(dir, "projects", "-Users-dev-decade-oss")
	if err := os.MkdirAll(projDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(projDir, "sess-1.jsonl")
	lines := `{"type":"assistant","uuid":"u1","cwd":"/Users/dev/decade-oss","timestamp":"2026-06-01T10:00:00Z","message":{"id":"msg_1","model":"claude-sonnet-4-5","usage":{"input_tokens":100,"output_tokens":40,"cache_read_input_tokens":300,"cache_creation_input_tokens":500,"cache_creation":{"ephemeral_5m_input_tokens":200,"ephemeral_1h_input_tokens":300}}}}
{"type":"assistant","uuid":"u2","isApiErrorMessage":true,"cwd":"/Users/dev/decade-oss","timestamp":"2026-06-01T10:01:00Z","message":{"id":"msg_err","model":"claude-sonnet-4-5","usage":{"input_tokens":999,"output_tokens":999}}}
{"type":"assistant","uuid":"u3","cwd":"/Users/dev/decade-oss","timestamp":"2026-06-01T10:02:00Z","message":{"id":"msg_syn","model":"<synthetic>","usage":{"input_tokens":888,"output_tokens":888}}}
`
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")
	res, err := ParseClaudeCodeWithOptions([]string{dir}, scanOptions{scanCachePathOverride: filepath.Join(dir, "cache.db")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("expected 1 valid claude entry, got %d: %+v", len(res.Entries), res.Entries)
	}
	e := res.Entries[0]
	if e.Project != "decade-oss" || e.CacheCreationInputTokens != 500 || e.CacheCreation1hInputTokens != 300 {
		t.Fatalf("unexpected claude entry: %+v", e)
	}
}

func TestDroidDisjointThinkingAndModelNormalization(t *testing.T) {
	if got := droidNormalizeSettingsModel("Claude-Sonnet-4-[Anthropic]"); got != "Claude-Sonnet-4" {
		t.Fatalf("normalized model = %q, want Claude-Sonnet-4", got)
	}
	settings := droidSessionSettings{
		Model:                 "Claude-Sonnet-4-[Anthropic]",
		ProviderLockTimestamp: "2026-06-01T10:00:00Z",
		TokenUsage: droidTokenUsage{
			InputTokens:         100,
			OutputTokens:        50,
			CacheCreationTokens: 20,
			CacheReadTokens:     10,
			ThinkingTokens:      80, // > OutputTokens; must stay disjoint!
		},
	}
	snap := droidSessionSnapshotFromSettings(settings, nil, droidSessionLogInfo{
		SessionID:   "d1",
		Project:     "app",
		TokenAnchor: time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC),
	})
	if snap.Usage.Output != 50 || snap.Usage.Reasoning != 80 || snap.Model != "Claude-Sonnet-4" {
		t.Fatalf("unexpected droid snapshot: %+v", snap)
	}
}

func TestCopilotCLINativeLogsAndOTelDedup(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("COPILOT_HOME", filepath.Join(home, ".copilot"))
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")

	// 1. Native Copilot CLI session-state
	sessDir := filepath.Join(home, ".copilot", "session-state", "sess-abc")
	if err := os.MkdirAll(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessDir, "workspace.yaml"), []byte("cwd: /work/my-repo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	eventsJSONL := `{"id":"e1","type":"session.start","timestamp":"2026-06-01T10:00:00Z","data":{"sessionId":"sess-abc","model":"claude-sonnet-4-5"}}
{"id":"e2","type":"user.message","timestamp":"2026-06-01T10:00:01Z","data":{"content":"hello"}}
{"id":"e3","type":"assistant.usage","timestamp":"2026-06-01T10:00:05Z","data":{"model":"claude-sonnet-4-5","apiCallId":"resp-shared-1","inputTokens":1000,"outputTokens":200,"cacheReadTokens":600,"cacheWriteTokens":100,"reasoningTokens":50}}
{"id":"e4","type":"assistant.usage","timestamp":"2026-06-01T10:01:05Z","data":{"model":"gpt-5.4","apiCallId":"resp-cli-only","inputTokens":500,"outputTokens":100,"cacheReadTokens":200,"cacheWriteTokens":0,"reasoningTokens":20}}
`
	if err := os.WriteFile(filepath.Join(sessDir, "events.jsonl"), []byte(eventsJSONL), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. OTel file containing BOTH the overlapping resp-shared-1 AND a unique OTel span
	otelDir := filepath.Join(home, ".copilot", "otel")
	if err := os.MkdirAll(otelDir, 0o700); err != nil {
		t.Fatal(err)
	}
	otelJSONL := `{"type":"span","name":"chat claude-sonnet-4-5","traceId":"t1","spanId":"s1","startTime":[1780308005,0],"attributes":{"gen_ai.operation.name":"chat","gen_ai.response.id":"resp-shared-1","gen_ai.response.model":"claude-sonnet-4-5","gen_ai.usage.input_tokens":1000,"gen_ai.usage.output_tokens":200,"gen_ai.usage.cache_read.input_tokens":600,"gen_ai.usage.cache_creation.input_tokens":100,"gen_ai.usage.reasoning.output_tokens":50}}
{"type":"span","name":"chat gpt-5.4","traceId":"t2","spanId":"s2","startTime":[1780308100,0],"attributes":{"gen_ai.operation.name":"chat","gen_ai.response.id":"resp-otel-only","gen_ai.response.model":"gpt-5.4","gen_ai.usage.input_tokens":400,"gen_ai.usage.output_tokens":120,"gen_ai.usage.cache_read.input_tokens":100,"gen_ai.usage.cache_creation.input_tokens":50,"gen_ai.usage.reasoning.output_tokens":30}}
`
	if err := os.WriteFile(filepath.Join(otelDir, "traces.jsonl"), []byte(otelJSONL), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := ParseCopilotWithOptions(scanOptions{scanCachePathOverride: filepath.Join(home, "cache.db")})
	if err != nil {
		t.Fatal(err)
	}
	// resp-shared-1 must collapse across session-state and OTel => 3 total entries.
	if len(res.Entries) != 3 {
		t.Fatalf("expected 3 deduped copilot entries, got %d: %+v", len(res.Entries), res.Entries)
	}
	byKey := map[string]TokenEntry{}
	for _, e := range res.Entries {
		byKey[e.DedupKey] = e
	}
	shared := byKey["copilot:resp:resp-shared-1"]
	if shared.InputTokens != 300 || shared.OutputTokens != 150 || shared.CachedInputTokens != 600 ||
		shared.CacheCreationInputTokens != 100 || shared.ReasoningOutputTokens != 50 {
		t.Fatalf("unexpected shared copilot entry: %+v", shared)
	}
	otelOnly := byKey["copilot:resp:resp-otel-only"]
	if otelOnly.InputTokens != 250 || otelOnly.OutputTokens != 90 || otelOnly.CachedInputTokens != 100 ||
		otelOnly.CacheCreationInputTokens != 50 || otelOnly.ReasoningOutputTokens != 30 {
		t.Fatalf("unexpected otel-only copilot entry: %+v", otelOnly)
	}
}

func TestDeepSeekHarnessZstdAndProjCache(t *testing.T) {
	home := t.TempDir()
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")

	// Write a concatenated two-frame .jsonl.zstd session under sessions/<slug>/<sid>/
	sessDir := filepath.Join(home, "sessions", "-work-dsh-repo", "dsh-sess-1")
	if err := os.MkdirAll(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	frame1 := `{"type":"session","version":4,"id":"dsh-sess-1","cwd":"/work/dsh-repo"}` + "\n" +
		`{"type":"user/message","sequence":1,"timestamp":"2026-06-01T10:00:00Z","data":{"message":{"role":"user"}}}` + "\n" +
		`{"type":"assistant/message","sequence":2,"timestamp":"2026-06-01T10:00:05Z","servedModel":"deepseek-reasoner","data":{"message":{"role":"assistant"},"usage":{"uncachedInputTokens":400,"cacheReadTokens":1200,"cacheWriteTokens":100,"outputTokens":300,"reasoningTokens":180,"totalTokens":2000}}}` + "\n"
	// Second frame repeats sequence 2 (replayed stream) and adds sequence 3.
	frame2 := `{"type":"assistant/message","sequence":2,"timestamp":"2026-06-01T10:00:05Z","servedModel":"deepseek-reasoner","data":{"message":{"role":"assistant"},"usage":{"uncachedInputTokens":400,"cacheReadTokens":1200,"cacheWriteTokens":100,"outputTokens":300,"reasoningTokens":180,"totalTokens":2000}}}` + "\n" +
		`{"type":"assistant/message","sequence":3,"timestamp":"2026-06-01T10:01:00Z","servedModel":"deepseek-v3.2","data":{"message":{"role":"assistant"},"usage":{"inputTokens":600,"cacheReadTokens":400,"cacheWriteTokens":0,"outputTokens":100,"reasoningTokens":0,"totalTokens":700}}}` + "\n"

	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	var zstdBuf bytes.Buffer
	zstdBuf.Write(enc.EncodeAll([]byte(frame1), nil))
	zstdBuf.Write(enc.EncodeAll([]byte(frame2), nil))
	enc.Close()
	if err := os.WriteFile(filepath.Join(sessDir, "session.jsonl.zstd"), zstdBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	// Write two projcache files: one for already-covered dsh-sess-1 (must be skipped)
	// and one for pruned dsh-sess-2 (must be parsed as fallback).
	projDir := filepath.Join(home, "storages", "session_projcache", "sessions")
	if err := os.MkdirAll(projDir, 0o700); err != nil {
		t.Fatal(err)
	}
	coveredCache, _ := json.Marshal(map[string]any{
		"sessionId": "dsh-sess-1",
		"cwd":       "/work/dsh-repo",
		"updatedAt": "2026-06-01T10:02:00Z",
		"rows":      map[string]any{"tokenUsage": map[string]any{"totals": map[string]any{"uncachedInputTokens": 99999}}},
	})
	if err := os.WriteFile(filepath.Join(projDir, "dsh-sess-1.json"), coveredCache, 0o600); err != nil {
		t.Fatal(err)
	}
	fallbackCache := `{"sessionId":"dsh-sess-2","cwd":"/work/other","model":"deepseek-chat","updatedAt":"2026-06-02T12:00:00Z","rows":{"tokenUsage":{"totals":{"uncachedInputTokens":150,"cacheReadTokens":350,"outputTokens":80,"reasoningTokens":0}}}}`
	if err := os.WriteFile(filepath.Join(projDir, "dsh-sess-2.json"), []byte(fallbackCache), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := ParseDSHWithOptions([]string{home}, scanOptions{scanCachePathOverride: filepath.Join(home, "cache.db")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 3 {
		t.Fatalf("expected 3 dsh entries (2 from zstd + 1 projcache fallback), got %d: %+v", len(res.Entries), res.Entries)
	}
	byKey := map[string]TokenEntry{}
	for _, e := range res.Entries {
		byKey[e.DedupKey] = e
	}
	s2 := byKey["deepseek-harness:dsh-sess-1:seq:2"]
	if s2.Model != "deepseek-reasoner" || s2.Project != "dsh-repo" ||
		s2.InputTokens != 400 || s2.OutputTokens != 120 || s2.ReasoningOutputTokens != 180 ||
		s2.CachedInputTokens != 1200 || s2.CacheCreationInputTokens != 100 {
		t.Fatalf("unexpected seq 2 dsh entry: %+v", s2)
	}
	s3 := byKey["deepseek-harness:dsh-sess-1:seq:3"]
	if s3.Model != "deepseek-v3.2" || s3.InputTokens != 200 || s3.CachedInputTokens != 400 || s3.OutputTokens != 100 {
		t.Fatalf("unexpected seq 3 dsh entry: %+v", s3)
	}
	fb := byKey["deepseek-harness:projcache:dsh-sess-2"]
	if fb.Model != "deepseek-chat" || fb.Project != "other" || fb.InputTokens != 150 || fb.CachedInputTokens != 350 || fb.OutputTokens != 80 {
		t.Fatalf("unexpected projcache fallback entry: %+v", fb)
	}
}

func TestAntigravityHubCacheCreateAndLocalIDE(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DECADE_COLLECTOR_ENABLE_ANTIGRAVITY_RPC_USAGE", "")

	number := func(n protowire.Number, v uint64) []byte {
		return protowire.AppendVarint(protowire.AppendTag(nil, n, protowire.VarintType), v)
	}
	blob := func(n protowire.Number, b []byte) []byte {
		return protowire.AppendBytes(protowire.AppendTag(nil, n, protowire.BytesType), b)
	}
	stamp := blob(1, number(1, 1797237938))
	usage := append(number(1, 35), number(2, 500)...)
	usage = append(usage, number(3, 200)...)
	usage = append(usage, number(5, 1000)...)
	usage = append(usage, number(6, 250)...) // cache creation
	usage = append(usage, number(9, 50)...)  // thinking
	step := append(stamp, blob(9, append(usage, blob(7, []byte("req-1"))...))...)

	for _, sub := range []string{"antigravity", "antigravity-ide"} {
		dir := filepath.Join(home, ".gemini", sub, "conversations")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		db, err := sql.Open(sqliteDriver, filepath.Join(dir, "c1.db"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("CREATE TABLE steps(metadata BLOB)"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("INSERT INTO steps VALUES (?)", step); err != nil {
			t.Fatal(err)
		}
		_ = db.Close()
	}

	results, err := ParseAntigravityWithOptions(scanOptions{FullScan: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results (antigravity + antigravity-ide), got %d", len(results))
	}
	for _, r := range results {
		if len(r.Entries) != 1 || r.Entries[0].CacheCreationInputTokens != 250 || r.Entries[0].OutputTokens != 150 {
			t.Fatalf("unexpected antigravity entry: %+v", r.Entries)
		}
	}
}

func TestAmpUsageLedgerAndProviderInputNormalization(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AMP_DATA_DIR", filepath.Join(home, "amp-data"))
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")

	threadsDir := filepath.Join(home, "amp-data", "threads", "my-proj")
	if err := os.MkdirAll(threadsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// 1. Thread JSON with authoritative usageLedger.events[] + duplicate message usage.
	// Must use ledger tokens (no double-counting from messages[]) while keeping session events.
	threadJSON := `{
		"created": "2026-06-01T10:00:00Z",
		"usageLedger": {
			"events": [
				{
					"id": "ev-1",
					"timestamp": "2026-06-01T10:00:05Z",
					"model": "claude-sonnet-4-5",
					"tokens": {"input": 120, "output": 80, "cacheRead": 500, "cacheWrite": 40, "reasoning": 20}
				}
			]
		},
		"messages": [
			{"role": "user", "timestamp": "2026-06-01T10:00:01Z"},
			{"role": "assistant", "id": "m-dup", "model": "claude-sonnet-4-5", "timestamp": "2026-06-01T10:00:05Z",
			 "usage": {"input_tokens": 999, "output_tokens": 999}}
		]
	}`
	if err := os.WriteFile(filepath.Join(threadsDir, "t-ledger.json"), []byte(threadJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. JSONL file comparing Anthropic input_tokens (disjoint from cache_read) vs OpenAI prompt_tokens (includes cached_tokens).
	threadJSONL := `{"id":"anth-1","role":"assistant","model":"claude-sonnet-4-5","timestamp":"2026-06-01T10:05:00Z","usage":{"input_tokens":200,"output_tokens":50,"cache_read_input_tokens":600,"cache_creation_input_tokens":100}}` + "\n" +
		`{"id":"oai-1","role":"assistant","model":"gpt-5.4","timestamp":"2026-06-01T10:06:00Z","usage":{"prompt_tokens":1000,"completion_tokens":90,"cached_tokens":700,"reasoning_tokens":30}}` + "\n"
	if err := os.WriteFile(filepath.Join(threadsDir, "t-stream.jsonl"), []byte(threadJSONL), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := ParseAmpWithOptions(scanOptions{scanCachePathOverride: filepath.Join(home, "cache.db")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 3 {
		t.Fatalf("expected 3 amp entries (1 ledger + 2 jsonl), got %d: %+v", len(res.Entries), res.Entries)
	}
	byKey := map[string]TokenEntry{}
	for _, e := range res.Entries {
		byKey[e.DedupKey] = e
	}
	ledger := byKey["amp:ledger:ev-1"]
	if ledger.InputTokens != 120 || ledger.OutputTokens != 60 || ledger.ReasoningOutputTokens != 20 ||
		ledger.CachedInputTokens != 500 || ledger.CacheCreationInputTokens != 40 {
		t.Fatalf("unexpected amp ledger entry: %+v", ledger)
	}
	anth := byKey["amp:msg:anth-1"]
	if anth.InputTokens != 200 || anth.CachedInputTokens != 600 || anth.CacheCreationInputTokens != 100 {
		t.Fatalf("anthropic input_tokens must not subtract cache_read: %+v", anth)
	}
	oai := byKey["amp:msg:oai-1"]
	if oai.InputTokens != 300 || oai.CachedInputTokens != 700 || oai.OutputTokens != 60 || oai.ReasoningOutputTokens != 30 {
		t.Fatalf("openai prompt_tokens must subtract cached_tokens: %+v", oai)
	}
	// Session events from t-ledger.json messages[] must still be preserved.
	if len(res.Events) < 4 {
		t.Fatalf("expected session events preserved from ledger thread, got %d", len(res.Events))
	}
}

func TestOpenCodeDualReadSQLiteAndLegacyJSON(t *testing.T) {
	home := t.TempDir()
	dataDir := filepath.Join(home, "opencode-data")
	t.Setenv("HOME", home)
	t.Setenv("OPENCODE_DATA_DIR", dataDir)
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// 1. SQLite database containing message m-shared (migrated) and m-sqlite-only.
	dbPath := filepath.Join(dataDir, "opencode.db")
	db, err := sql.Open(sqliteDriver, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE session (id TEXT PRIMARY KEY, directory TEXT);
		CREATE TABLE message (id TEXT PRIMARY KEY, session_id TEXT, time_created INT, data TEXT);
		INSERT INTO session VALUES ('s1', '/work/repo');
		INSERT INTO message VALUES ('m-shared', 's1', 1780300800000, '{"role":"assistant","modelID":"claude-sonnet-4-5","time":{"created":1780300800000},"tokens":{"input":100,"output":40,"reasoning":0,"cache":{"read":300,"write":80}}}');
		INSERT INTO message VALUES ('m-sqlite-only', 's1', 1780300900000, '{"role":"assistant","modelID":"gpt-5.4","time":{"created":1780300900000},"tokens":{"input":200,"output":50,"reasoning":10,"cache":{"read":100,"write":0}}}');
	`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	// 2. Legacy storage/message/ containing duplicate m-shared AND unmigrated m-legacy-only.
	legacyDir := filepath.Join(dataDir, "storage", "message", "s1")
	if err := os.MkdirAll(legacyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	sharedJSON := `{"id":"m-shared","role":"assistant","modelID":"claude-sonnet-4-5","time":{"created":1780300800000},"path":{"cwd":"/work/repo"},"tokens":{"input":100,"output":40,"reasoning":0,"cache":{"read":300,"write":80}}}`
	legacyOnlyJSON := `{"id":"m-legacy-only","role":"assistant","modelID":"claude-sonnet-4-5","time":{"created":1780300700000},"path":{"cwd":"/work/repo"},"tokens":{"input":50,"output":25,"reasoning":5,"cache":{"read":150,"write":60}}}`
	if err := os.WriteFile(filepath.Join(legacyDir, "m-shared.json"), []byte(sharedJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "m-legacy-only.json"), []byte(legacyOnlyJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := ParseOpenCodeWithOptions(scanOptions{scanCachePathOverride: filepath.Join(home, "cache.db")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 3 {
		t.Fatalf("expected 3 dual-read deduped opencode entries, got %d: %+v", len(res.Entries), res.Entries)
	}
	byKey := map[string]TokenEntry{}
	for _, e := range res.Entries {
		byKey[e.DedupKey] = e
	}
	legacy := byKey["opencode:m-legacy-only"]
	if legacy.InputTokens != 50 || legacy.CachedInputTokens != 150 || legacy.CacheCreationInputTokens != 60 {
		t.Fatalf("unexpected legacy opencode entry: %+v", legacy)
	}
}

func TestOMPForkDedupAndCache(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")

	sessDir := filepath.Join(home, ".omp", "agent", "sessions", "--work-omp-app--")
	if err := os.MkdirAll(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	sharedLine := `{"type":"message","id":"msg-1","timestamp":"2026-06-01T10:00:05Z","cwd":"/work/omp-app","message":{"role":"assistant","model":"claude-sonnet-4-5","usage":{"input":100,"output":40,"cacheRead":200,"cacheWrite":50}}}` + "\n"
	forkExtra := `{"type":"message","id":"msg-2","timestamp":"2026-06-01T10:01:05Z","cwd":"/work/omp-app","message":{"role":"assistant","model":"claude-sonnet-4-5","usage":{"input":80,"output":30,"cacheRead":100,"cacheWrite":0}}}` + "\n"
	if err := os.WriteFile(filepath.Join(sessDir, "orig.jsonl"), []byte(sharedLine), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessDir, "fork.jsonl"), []byte(sharedLine+forkExtra), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := ParseOMPWithOptions(scanOptions{scanCachePathOverride: filepath.Join(home, "cache.db")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 2 {
		t.Fatalf("expected 2 deduped omp entries across fork, got %d: %+v", len(res.Entries), res.Entries)
	}
}

func TestCursorGlobalDiskKVFallback(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "state.vscdb")
	db, err := sql.Open(sqliteDriver, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE cursorDiskKV (key TEXT PRIMARY KEY, value TEXT);
		INSERT INTO cursorDiskKV VALUES ('bubbleId:comp-1:bub-user', '{"type":1,"bubbleId":"bub-user","createdAt":"2026-06-01T10:00:00Z"}');
		INSERT INTO cursorDiskKV VALUES ('bubbleId:comp-1:bub-asst', '{"type":2,"bubbleId":"bub-asst","modelInfo":{"modelName":"claude-sonnet-4-5"},"tokenCount":{"inputTokens":400,"outputTokens":120},"timingInfo":{"clientEndTime":1780308005000}}');
	`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	entries, events, err := parseCursorGlobalDiskKV(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Model != "claude-sonnet-4-5" || entries[0].InputTokens != 400 || entries[0].OutputTokens != 120 {
		t.Fatalf("unexpected cursorDiskKV entries: %+v", entries)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 cursorDiskKV events (user + assistant), got %d", len(events))
	}
}

func TestCopilotCLIShutdownFallbackAndVSCodeDebugLog(t *testing.T) {
	dir := t.TempDir()
	// 1. session.shutdown fallback when no assistant.usage rows exist
	shutdownPath := filepath.Join(dir, "sess-shutdown", "events.jsonl")
	if err := os.MkdirAll(filepath.Dir(shutdownPath), 0o700); err != nil {
		t.Fatal(err)
	}
	shutdownJSONL := `{"id":"e1","type":"session.start","timestamp":"2026-06-01T10:00:00Z","data":{"sessionId":"sess-shutdown","cwd":"/work/repo"}}` + "\n" +
		`{"id":"e2","type":"session.shutdown","timestamp":"2026-06-01T10:05:00Z","data":{"modelMetrics":{"claude-sonnet-4-5":{"usage":{"inputTokens":1000,"outputTokens":200,"cacheReadTokens":700,"cacheWriteTokens":100,"reasoningTokens":40}}}}}` + "\n"
	if err := os.WriteFile(shutdownPath, []byte(shutdownJSONL), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := parseCopilotCLISessionFile(shutdownPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("expected 1 shutdown fallback entry, got %d: %+v", len(res.Entries), res.Entries)
	}
	e := res.Entries[0]
	if e.Project != "repo" || e.InputTokens != 200 || e.OutputTokens != 160 || e.CachedInputTokens != 700 ||
		e.CacheCreationInputTokens != 100 || e.ReasoningOutputTokens != 40 {
		t.Fatalf("unexpected shutdown fallback entry: %+v", e)
	}

	// 2. VS Code Copilot Chat debug-logs/*/main.jsonl opt-in parser
	wsDir := filepath.Join(dir, "ws-hash")
	debugPath := filepath.Join(wsDir, "GitHub.copilot-chat", "debug-logs", "dbg-1", "main.jsonl")
	if err := os.MkdirAll(filepath.Dir(debugPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "workspace.json"), []byte(`{"folder":"file:///work/vscode-proj"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	dbgJSONL := `{"type":"llm_response","timestamp":"2026-06-01T11:00:00Z","responseId":"vsc-resp-1","model":"gpt-5.4","usage":{"promptTokens":800,"completionTokens":150,"cachedTokens":500,"reasoningTokens":30}}` + "\n"
	if err := os.WriteFile(debugPath, []byte(dbgJSONL), 0o600); err != nil {
		t.Fatal(err)
	}
	dbgRes, err := parseCopilotVSCodeDebugLogFile(debugPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(dbgRes.Entries) != 1 {
		t.Fatalf("expected 1 vscode debug log entry, got %d: %+v", len(dbgRes.Entries), dbgRes.Entries)
	}
	d := dbgRes.Entries[0]
	if d.Project != "vscode-proj" || d.DedupKey != "copilot:resp:vsc-resp-1" ||
		d.InputTokens != 300 || d.OutputTokens != 120 || d.CachedInputTokens != 500 || d.ReasoningOutputTokens != 30 {
		t.Fatalf("unexpected vscode debug log entry: %+v", d)
	}
}
