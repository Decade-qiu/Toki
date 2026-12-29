package agents

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClassifyCodexRolloutSource(t *testing.T) {
	cases := []struct {
		name       string
		originator string
		rawSource  interface{}
		want       string
	}{
		{"tui_cli", "codex-tui", "cli", "codex-cli"},
		{"tui_via_app_server_vscode", "codex-tui", "vscode", "codex-cli"},
		{"tui_subagent", "codex-tui", map[string]interface{}{"subagent": map[string]interface{}{"other": "guardian"}}, "codex-cli"},
		{"cli_rs", "codex_cli_rs", "cli", "codex-cli"},
		{"exec", "codex_exec", "exec", "codex-cli"},
		{"desktop_vscode", "Codex Desktop", "vscode", "codex"},
		{"desktop_guardian", "Codex Desktop", map[string]interface{}{"subagent": map[string]interface{}{"other": "guardian"}}, "codex"},
		{"work_desktop", "codex_work_desktop", "vscode", "codex"},
		{"vscode_ext", "codex_vscode", "vscode", "codex"},
		{"fallback_cli", "", "cli", "codex-cli"},
		{"fallback_exec", "", "exec", "codex-cli"},
		{"fallback_vscode", "", "vscode", "codex"},
		{"fallback_empty", "", nil, "codex"},
	}
	for _, tc := range cases {
		if got := classifyCodexRolloutSource(tc.originator, tc.rawSource); got != tc.want {
			t.Errorf("%s: classifyCodexRolloutSource(%q, %#v) = %q, want %q", tc.name, tc.originator, tc.rawSource, got, tc.want)
		}
	}
}

func TestCodexCLISplitCrossSurfaceReplayAndAppend(t *testing.T) {
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")
	root := t.TempDir()
	sessionsDir := filepath.Join(root, "sessions", "2026", "12", "29")
	if err := os.MkdirAll(sessionsDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// 1. CLI TUI session routed through app-server (source="vscode", originator="codex-tui")
	//    with a SKILL.md read so we also verify SkillTokens attribution for codex-cli.
	tuiPath := filepath.Join(sessionsDir, "rollout-tui.jsonl")
	tuiLog := `{"type":"session_meta","timestamp":"2026-12-29T01:00:00Z","payload":{"id":"cli-parent","cwd":"/work/decade","originator":"codex-tui","source":"vscode"}}
{"type":"turn_context","timestamp":"2026-12-29T01:00:01Z","payload":{"model":"gpt-6.3-astra"}}
{"type":"response_item","timestamp":"2026-12-29T01:00:02Z","payload":{"type":"custom_tool_call","name":"exec","input":"await tools.exec_command({cmd:\"cat /skills/pdf/SKILL.md\"})"}}
{"type":"event_msg","timestamp":"2026-12-29T01:00:03Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100,"cached_input_tokens":60,"output_tokens":40,"reasoning_output_tokens":10,"total_tokens":140},"total_token_usage":{"input_tokens":100,"cached_input_tokens":60,"output_tokens":40,"reasoning_output_tokens":10,"total_tokens":140}}}}
`
	if err := os.WriteFile(tuiPath, []byte(tuiLog), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. Non-interactive `codex exec` session.
	execPath := filepath.Join(sessionsDir, "rollout-exec.jsonl")
	execLog := `{"type":"session_meta","timestamp":"2026-12-29T01:05:00Z","payload":{"id":"cli-exec","cwd":"/work/decade","originator":"codex_exec","source":"exec"}}
{"type":"turn_context","timestamp":"2026-12-29T01:05:01Z","payload":{"model":"gpt-6.3-astra"}}
{"type":"event_msg","timestamp":"2026-12-29T01:05:02Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":50,"output_tokens":20,"total_tokens":70},"total_token_usage":{"input_tokens":50,"output_tokens":20,"total_tokens":70}}}}
`
	if err := os.WriteFile(execPath, []byte(execLog), 0o600); err != nil {
		t.Fatal(err)
	}

	// 3. Codex Desktop child forked from the CLI parent: replays the parent's
	//    140-token turn before its first turn_context, then adds a new 300-token Desktop turn.
	desktopPath := filepath.Join(sessionsDir, "rollout-desktop.jsonl")
	desktopLog := `{"type":"session_meta","timestamp":"2026-12-29T01:10:00Z","payload":{"id":"desktop-child","forked_from_id":"cli-parent","cwd":"/work/decade","originator":"Codex Desktop","source":"vscode"}}
{"type":"event_msg","timestamp":"2026-12-29T01:10:01Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100,"cached_input_tokens":60,"output_tokens":40,"reasoning_output_tokens":10,"total_tokens":140},"total_token_usage":{"input_tokens":100,"cached_input_tokens":60,"output_tokens":40,"reasoning_output_tokens":10,"total_tokens":140}}}}
{"type":"turn_context","timestamp":"2026-12-29T01:10:02Z","payload":{"model":"gpt-6.3-astra"}}
{"type":"event_msg","timestamp":"2026-12-29T01:10:03Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":250,"output_tokens":50,"total_tokens":300},"total_token_usage":{"input_tokens":350,"cached_input_tokens":60,"output_tokens":90,"reasoning_output_tokens":10,"total_tokens":440}}}}
`
	if err := os.WriteFile(desktopPath, []byte(desktopLog), 0o600); err != nil {
		t.Fatal(err)
	}

	opts := scanOptions{StateDir: t.TempDir(), AllowPreAggregatedBuckets: true}
	// Run twice to exercise both fresh parse and aggregated SQLite cache hit.
	for pass := range 2 {
		res, err := ParseCodexDirsWithOptions([]string{root}, opts)
		if err != nil {
			t.Fatalf("pass %d: %v", pass, err)
		}
		bySource := map[string]BucketPayload{}
		for _, b := range bucketsFromResult(res) {
			bySource[b.Source] = b
		}
		if len(bySource) != 2 {
			t.Fatalf("pass %d: expected codex + codex-cli buckets, got %+v", pass, bySource)
		}
		cliBucket := bySource["codex-cli"]
		// TUI (40 uncached + 60 cached + 30 out + 10 reasoning = 140) + exec (50 + 20 = 70) = 210
		if cliBucket.InputTokens != 90 || cliBucket.CachedInputTokens != 60 || cliBucket.OutputTokens != 50 || cliBucket.ReasoningOutputTokens != 10 {
			t.Fatalf("pass %d: unexpected codex-cli bucket: %+v", pass, cliBucket)
		}
		if cliBucket.SkillTokens["pdf"] != 140 || cliBucket.SkillCounts["pdf"] != 1 {
			t.Fatalf("pass %d: unexpected codex-cli skill attribution: %+v", pass, cliBucket)
		}
		deskBucket := bySource["codex"]
		// Inherited 140-token replay from cli-parent must be deduplicated; only the 300-token Desktop turn survives.
		if deskBucket.InputTokens != 250 || deskBucket.OutputTokens != 50 || deskBucket.CachedInputTokens != 0 {
			t.Fatalf("pass %d: unexpected codex bucket (replay leak?): %+v", pass, deskBucket)
		}

		sessionCount := map[string]int{}
		for _, s := range sessionsFromResult(res, "codex") {
			sessionCount[s.Source]++
		}
		if sessionCount["codex-cli"] != 2 || sessionCount["codex"] != 1 {
			t.Fatalf("pass %d: unexpected session counts: %+v", pass, sessionCount)
		}
	}

	// Incremental append to the codex-cli file must keep attributing new rows to codex-cli.
	appended := `{"type":"turn_context","timestamp":"2026-12-29T01:15:00Z","payload":{"model":"gpt-6.3-astra"}}
{"type":"event_msg","timestamp":"2026-12-29T01:15:01Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":80,"output_tokens":20,"total_tokens":100},"total_token_usage":{"input_tokens":130,"output_tokens":40,"total_tokens":170}}}}
`
	if err := os.WriteFile(execPath, []byte(execLog+appended), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := ParseCodexDirsWithOptions([]string{root}, opts)
	if err != nil {
		t.Fatal(err)
	}
	bySource := map[string]BucketPayload{}
	for _, b := range bucketsFromResult(res) {
		bySource[b.Source] = b
	}
	if bySource["codex-cli"].InputTokens != 170 || bySource["codex-cli"].OutputTokens != 70 {
		t.Fatalf("after append: unexpected codex-cli bucket: %+v", bySource["codex-cli"])
	}
	if bySource["codex"].InputTokens != 250 || bySource["codex"].OutputTokens != 50 {
		t.Fatalf("after append: codex bucket changed unexpectedly: %+v", bySource["codex"])
	}
}
