package agents

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestCodexParserRegression(t *testing.T) {
	root := t.TempDir()
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")

	sessionsDir := filepath.Join(root, "sessions", "2026", "07")
	if err := os.MkdirAll(sessionsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	rollout := filepath.Join(sessionsDir, "rollout-2026-07-25.jsonl")
	fixture := "" +
		`{"type":"session_meta","timestamp":"2026-07-25T10:00:00Z","payload":{"id":"codex-sess-1","cwd":"/work/toki"}}` + "\n" +
		`{"type":"turn_context","timestamp":"2026-07-25T10:00:01Z","payload":{"model":"gpt-5.4"}}` + "\n" +
		`{"type":"event_msg","timestamp":"2026-07-25T10:00:02Z","payload":{"type":"user_message","message":"review this"}}` + "\n" +
		`{"type":"response_item","timestamp":"2026-07-25T10:00:03Z","payload":{"type":"function_call","name":"mcp__github__search","call_id":"call-1"}}` + "\n" +
		`{"type":"event_msg","timestamp":"2026-07-25T10:00:04Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":200,"cached_input_tokens":80,"output_tokens":60,"reasoning_output_tokens":15,"total_tokens":260},"total_token_usage":{"input_tokens":200,"cached_input_tokens":80,"output_tokens":60,"reasoning_output_tokens":15,"total_tokens":260}}}}` + "\n" +
		`{not valid json` + "\n"
	if err := os.WriteFile(rollout, []byte(fixture), 0o600); err != nil {
		t.Fatal(err)
	}

	opts := scanOptions{
		StateDir:              root,
		scanCachePathOverride: filepath.Join(root, "cache.db"),
	}
	res, err := ParseCodexDirsWithOptions([]string{root}, opts)
	if err != nil {
		t.Fatalf("ParseCodexDirsWithOptions: %v", err)
	}
	if len(res.Entries) != 2 {
		t.Fatalf("got %d entries, want 2 (MCP + token): %+v", len(res.Entries), res.Entries)
	}
	buckets := AggregateToBuckets(res.Entries)
	if len(buckets) != 1 {
		t.Fatalf("got %d buckets, want 1: %+v", len(buckets), buckets)
	}
	b := buckets[0]
	if b.Source != "codex" || b.Model != "gpt-5.4" || b.Project != "toki" {
		t.Fatalf("unexpected metadata: %+v", b)
	}
	// InputTokens = 200 - 80 cached = 120; OutputTokens = 60 - 15 reasoning = 45.
	if b.InputTokens != 120 || b.CachedInputTokens != 80 || b.OutputTokens != 45 || b.ReasoningOutputTokens != 15 {
		t.Fatalf("unexpected token breakdown: %+v", b)
	}
	if b.MCPCounts["github"] != 1 {
		t.Fatalf("expected MCPCounts[github]=1, got %+v", b.MCPCounts)
	}
}

func TestClaudeCodeParserRegression(t *testing.T) {
	root := t.TempDir()
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")

	projDir := filepath.Join(root, "projects", "-work-toki")
	if err := os.MkdirAll(projDir, 0o700); err != nil {
		t.Fatal(err)
	}
	transcript := filepath.Join(projDir, "session-main.jsonl")
	fixture := "" +
		`{"type":"user","uuid":"u-0","sessionId":"claude-s1","cwd":"/work/toki","timestamp":"2026-07-25T11:00:00Z","message":{"role":"user","content":"check tests"}}` + "\n" +
		`{"type":"assistant","uuid":"u-1","sessionId":"claude-s1","cwd":"/work/toki","timestamp":"2026-07-25T11:00:05Z","message":{"id":"msg_01","model":"claude-sonnet-4-5","usage":{"input_tokens":120,"output_tokens":50,"cache_read_input_tokens":400,"cache_creation_input_tokens":100},"content":[{"type":"tool_use","name":"Skill","input":{"skill":"review"}},{"type":"tool_use","name":"mcp__docs__lookup","input":{}}]}}` + "\n" +
		// Streaming duplicate of the same message ID with higher output tokens should collapse.
		`{"type":"assistant","uuid":"u-1b","sessionId":"claude-s1","cwd":"/work/toki","timestamp":"2026-07-25T11:00:06Z","message":{"id":"msg_01","model":"claude-sonnet-4-5","usage":{"input_tokens":120,"output_tokens":75,"cache_read_input_tokens":400,"cache_creation_input_tokens":100},"content":[{"type":"text","text":"done"}]}}` + "\n"
	if err := os.WriteFile(transcript, []byte(fixture), 0o600); err != nil {
		t.Fatal(err)
	}

	opts := scanOptions{
		StateDir:              root,
		scanCachePathOverride: filepath.Join(root, "cache.db"),
	}
	res, err := ParseClaudeCodeWithOptions([]string{root}, opts)
	if err != nil {
		t.Fatalf("ParseClaudeCodeWithOptions: %v", err)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("got %d entries, want 1 deduplicated entry: %+v", len(res.Entries), res.Entries)
	}
	e := res.Entries[0]
	if e.Project != "toki" || e.Model != "claude-sonnet-4-5" {
		t.Fatalf("unexpected dimensions: %+v", e)
	}
	if e.InputTokens != 120 || e.OutputTokens != 75 || e.CachedInputTokens != 400 || e.CacheCreationInputTokens != 100 {
		t.Fatalf("unexpected tokens: %+v", e)
	}
	if e.SkillCounts["review"] != 1 {
		t.Fatalf("expected skill review=1, got %+v", e.SkillCounts)
	}
	if e.MCPCounts["docs"] != 1 {
		t.Fatalf("expected MCP docs=1, got %+v", e.MCPCounts)
	}
	sessions := ExtractSessions(res.Events, "claude-code")
	if len(sessions) != 1 || sessions[0].UserMessageCount != 1 {
		t.Fatalf("unexpected sessions: %+v", sessions)
	}
}

func TestOpenCodeParserMalformedLegacyIgnored(t *testing.T) {
	home := t.TempDir()
	dataDir := filepath.Join(home, "opencode-data")
	t.Setenv("HOME", home)
	t.Setenv("OPENCODE_DATA_DIR", dataDir)
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")

	legacyDir := filepath.Join(dataDir, "storage", "message", "sess-1")
	if err := os.MkdirAll(legacyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	validMsg := `{"id":"msg-ok","role":"assistant","modelID":"gpt-5.4","time":{"created":1780300800000},"path":{"cwd":"/work/toki"},"tokens":{"input":90,"output":30,"reasoning":10,"cache":{"read":200,"write":40}}}`
	if err := os.WriteFile(filepath.Join(legacyDir, "msg-ok.json"), []byte(validMsg), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "msg-corrupt.json"), []byte(`{"broken`), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := ParseOpenCodeWithOptions(scanOptions{
		StateDir:              home,
		scanCachePathOverride: filepath.Join(home, "cache.db"),
	})
	if err != nil {
		t.Fatalf("ParseOpenCodeWithOptions: %v", err)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("got %d entries, want 1: %+v", len(res.Entries), res.Entries)
	}
	e := res.Entries[0]
	if e.Project != "toki" || e.InputTokens != 90 || e.OutputTokens != 30 || e.ReasoningOutputTokens != 10 || e.CachedInputTokens != 200 || e.CacheCreationInputTokens != 40 {
		t.Fatalf("unexpected opencode entry: %+v", e)
	}
}

func TestGeminiParserMalformedSessionSkipped(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "gemini-home")
	t.Setenv("HOME", home)
	t.Setenv("GEMINI_CLI_HOME", root)
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")

	chatsDir := filepath.Join(root, "tmp", "toki-slug", "chats")
	if err := os.MkdirAll(chatsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "projects.json"), []byte(`{"projects":{"/work/toki":"toki-slug"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	valid := `{"sessionId":"g1","messages":[{"id":"u1","type":"user","timestamp":"2026-07-25T09:00:00Z"},{"id":"a1","type":"gemini","model":"gemini-2.5-pro","timestamp":"2026-07-25T09:00:02Z","tokens":{"input":500,"output":120,"cached":200,"thoughts":300,"tool":25,"total":1145}}]}`
	if err := os.WriteFile(filepath.Join(chatsDir, "session-good.json"), []byte(valid), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chatsDir, "session-bad.json"), []byte(`not-json`), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := ParseGeminiCLIWithOptions(scanOptions{
		StateDir:              home,
		scanCachePathOverride: filepath.Join(home, "cache.db"),
	})
	if err != nil {
		t.Fatalf("ParseGeminiCLIWithOptions: %v", err)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("got %d entries, want 1: %+v", len(res.Entries), res.Entries)
	}
	e := res.Entries[0]
	// uncached = (500 - 200) + 25 tool = 325
	if e.Project != "toki" || e.InputTokens != 325 || e.OutputTokens != 120 || e.CachedInputTokens != 200 || e.ReasoningOutputTokens != 300 {
		t.Fatalf("unexpected gemini entry: %+v", e)
	}
}

func TestCursorWorkspacesParserRegression(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	userDir := cursorUserDataDir(home)
	globalDir := filepath.Join(userDir, "User", "globalStorage")
	wsHash := "ws-abc123"
	wsDir := filepath.Join(userDir, "User", "workspaceStorage", wsHash)
	if err := os.MkdirAll(globalDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(wsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "workspace.json"), []byte(`{"folder":"file:///work/toki-app"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// Build a workspace state.vscdb with an original chat and a forked copy
	// containing the same pre-fork assistant turn plus one new turn.
	wsDBPath := filepath.Join(wsDir, "state.vscdb")
	wsDB, err := sql.Open(sqliteDriver, wsDBPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wsDB.Exec(`CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)`); err != nil {
		t.Fatal(err)
	}
	ts1 := time.Date(2026, 7, 25, 14, 0, 0, 0, time.UTC).UnixMilli()
	ts2 := time.Date(2026, 7, 25, 14, 5, 0, 0, time.UTC).UnixMilli()
	chatOrig := `{"sessionId":"orig-1","messages":[{"role":"user","timestamp":1784987990000},{"role":"assistant","model":"claude-sonnet-4-5","timestamp":` +
		formatInt64(ts1) + `,"usage":{"input_tokens":300,"output_tokens":90,"cache_read_input_tokens":150}}]}`
	chatFork := `{"sessionId":"fork-2","messages":[{"role":"assistant","model":"claude-sonnet-4-5","timestamp":` +
		formatInt64(ts1) + `,"usage":{"input_tokens":300,"output_tokens":90,"cache_read_input_tokens":150}},{"role":"assistant","model":"claude-sonnet-4-5","timestamp":` +
		formatInt64(ts2) + `,"usage":{"input_tokens":120,"output_tokens":40,"cache_read_input_tokens":50}}]}`
	if _, err := wsDB.Exec(`INSERT INTO ItemTable VALUES ('aiChat.orig', ?), ('aiChat.fork', ?)`, chatOrig, chatFork); err != nil {
		t.Fatal(err)
	}
	if err := wsDB.Close(); err != nil {
		t.Fatal(err)
	}

	stateDBPath := filepath.Join(globalDir, "state.vscdb")
	res, err := ParseCursorWorkspacesWithOptions(stateDBPath, scanOptions{StateDir: home})
	if err != nil {
		t.Fatalf("ParseCursorWorkspacesWithOptions: %v", err)
	}
	// Pre-fork assistant turn must deduplicate across orig-1 and fork-2.
	if len(res.Entries) != 2 {
		t.Fatalf("got %d entries, want 2 deduped entries: %+v", len(res.Entries), res.Entries)
	}
	var totalIn, totalOut, totalCached int64
	for _, e := range res.Entries {
		if e.Source != "cursor" || e.Project != "toki-app" {
			t.Fatalf("unexpected cursor metadata: %+v", e)
		}
		totalIn += e.InputTokens
		totalOut += e.OutputTokens
		totalCached += e.CachedInputTokens
	}
	if totalIn != 420 || totalOut != 130 || totalCached != 200 {
		t.Fatalf("unexpected totals: in=%d out=%d cached=%d", totalIn, totalOut, totalCached)
	}
}

func TestCollectParallelStateDirsNoCrossTalk(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("DECADE_COLLECTOR_ANTIGRAVITY_RPC", "0")
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")

	// Seed one small Codex session so both parallel Collect calls exercise the
	// SQLite scan cache independently in their own StateDir.
	codexDir := filepath.Join(home, ".codex", "sessions")
	if err := os.MkdirAll(codexDir, 0o700); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"session_meta","timestamp":"2026-07-25T10:00:00Z","payload":{"id":"p1","cwd":"/work/toki"}}` + "\n" +
		`{"type":"turn_context","timestamp":"2026-07-25T10:00:01Z","payload":{"model":"gpt-5.4"}}` + "\n" +
		`{"type":"event_msg","timestamp":"2026-07-25T10:00:02Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":50,"output_tokens":20,"total_tokens":70},"total_token_usage":{"input_tokens":50,"output_tokens":20,"total_tokens":70}}}}` + "\n"
	if err := os.WriteFile(filepath.Join(codexDir, "rollout.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}

	stateA := filepath.Join(t.TempDir(), "state-a")
	stateB := filepath.Join(t.TempDir(), "state-b")
	if err := os.MkdirAll(stateA, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stateB, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateA, "canonical-hostname"), []byte("host-alpha\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateB, "canonical-hostname"), []byte("host-beta\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	results := make([]Result, 2)
	errs := make([]error, 2)
	dirs := []string{stateA, stateB}
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = Collect(context.Background(), Options{StateDir: dirs[idx]})
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("Collect[%d] error: %v", i, err)
		}
	}
	if results[0].Hostname != "host-alpha" || results[1].Hostname != "host-beta" {
		t.Fatalf("hostnames leaked across parallel collects: %q, %q", results[0].Hostname, results[1].Hostname)
	}
	if len(results[0].Buckets) != 1 || results[0].Buckets[0].Hostname != "host-alpha" {
		t.Fatalf("unexpected stateA buckets: %+v", results[0].Buckets)
	}
	if len(results[1].Buckets) != 1 || results[1].Buckets[0].Hostname != "host-beta" {
		t.Fatalf("unexpected stateB buckets: %+v", results[1].Buckets)
	}
	if _, err := os.Stat(filepath.Join(stateA, "scan-cache.db")); err != nil {
		t.Fatalf("expected isolated scan-cache.db in stateA: %v", err)
	}
	if _, err := os.Stat(filepath.Join(stateB, "scan-cache.db")); err != nil {
		t.Fatalf("expected isolated scan-cache.db in stateB: %v", err)
	}
}

func formatInt64(v int64) string {
	return strconv.FormatInt(v, 10)
}
