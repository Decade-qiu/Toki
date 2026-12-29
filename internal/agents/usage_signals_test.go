package agents

import (
	"database/sql"
	"google.golang.org/protobuf/encoding/protowire"
	"os"
	"path/filepath"
	"testing"
)

func TestCodexDesktopSignals(t *testing.T) {
	call := map[string]any{"type": "function_call", "namespace": "mcp__cua_repl", "name": "js"}
	obj := map[string]any{"type": "response_item", "payload": call}
	if n := countCodexMCPToolUses(obj); len(n) != 1 || n["cua_repl"] != 1 {
		t.Fatal(n)
	}
	call["name"] = "mcp__docs__read"
	if n := countCodexMCPToolUses(obj); len(n) != 1 || n["docs"] != 1 {
		t.Fatal(n)
	}
	call["type"] = "function_call_output"
	if n := countCodexMCPToolUses(obj); len(n) != 0 {
		t.Fatal(n)
	}
	obj["payload"] = map[string]any{"type": "custom_tool_call", "name": "exec", "input": `
    // tools.exec_command({cmd:"cat /skills/comment/SKILL.md"})
    const unused = () => tools.exec_command({cmd:"cat /skills/unused/SKILL.md"});
    const example = 'tools.exec_command({cmd:"cat /skills/quoted/SKILL.md"})';
    await Promise.all([tools.exec_command({cmd:"cat /skills/pdf/SKILL.md"}),
      tools.exec_command({'cmd':'head -60 /skills/docs/SKILL.md'})]);
    await tools.exec_command({cmd:"rg /skills/search/SKILL.md"});
    await tools.exec_command({cmd:"echo /skills/echo/SKILL.md"});
    await tools.exec_command({cmd:"cat /skills/" + dynamic + "/SKILL.md"});
    `}
	if n := countCodexSkillReads(obj); len(n) != 2 || n["pdf"] != 1 || n["docs"] != 1 {
		t.Fatal(n)
	}
	if n := codexProgrammaticMCPToolUses("await tools.mcp__docs__read({}); // tools.mcp__x__fake()"); len(n) != 1 || n["docs"] != 1 {
		t.Fatal(n)
	}
}

func TestCodexSkillTokenBoundary(t *testing.T) {
	file := filepath.Join(t.TempDir(), "rollout.jsonl")
	input := `{"type":"turn_context","timestamp":"2026-12-17T00:00:00Z","payload":{"model":"gpt-5"}}
{"type":"response_item","timestamp":"2026-12-17T00:01:00Z","payload":{"type":"custom_tool_call","name":"exec","input":"await tools.exec_command({cmd:\"cat /s/pdf/SKILL.md\"})"}}
{"type":"event_msg","timestamp":"2026-12-17T00:02:00Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100,"cached_input_tokens":60,"output_tokens":40,"reasoning_output_tokens":10,"total_tokens":140},"total_token_usage":{"input_tokens":100,"output_tokens":40,"total_tokens":140}}}}
{"type":"turn_context","timestamp":"2026-12-17T00:03:00Z","payload":{"model":"gpt-5"}}
{"type":"event_msg","timestamp":"2026-12-17T00:04:00Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":200,"output_tokens":5,"total_tokens":205},"total_token_usage":{"input_tokens":300,"output_tokens":45,"total_tokens":345}}}}
`
	if err := os.WriteFile(file, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := parseCodexFileFrom(file, 0, nil, "codex", nil)
	if err != nil {
		t.Fatal(err)
	}
	rows := AggregateToBuckets(res.Entries)
	if len(rows) != 1 || rows[0].SkillTokens["pdf"] != 140 || rows[0].SkillCounts["pdf"] != 1 || rows[0].OutputTokens != 35 {
		t.Fatalf("%+v", rows)
	}
}

func TestHubSessionsDeduplicateBranches(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	dir := filepath.Join(h, ".gemini", "antigravity", "conversations")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	field := func(n protowire.Number, b []byte) []byte {
		return protowire.AppendBytes(protowire.AppendTag(nil, n, protowire.BytesType), b)
	}
	step := func(id string, offset int64) []byte {
		ts := protowire.AppendVarint(protowire.AppendTag(nil, 1, protowire.VarintType), uint64(1797237938+offset))
		return append(field(1, ts), field(12, []byte(id))...)
	}
	for _, name := range []string{"a-branch.db", "b-copy.db", "z-parent.db"} {
		db, err := sql.Open(sqliteDriver, filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("CREATE TABLE steps(step_type INTEGER,metadata BLOB); CREATE TABLE parent_references(idx INTEGER)"); err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("INSERT INTO steps VALUES(14,?),(15,?),(132,?)", step("user", 0), step("answer", 3), step("tool", 6)); err != nil {
			t.Fatal(err)
		}
		if name != "z-parent.db" {
			if _, err = db.Exec("INSERT INTO parent_references VALUES (1)"); err != nil {
				t.Fatal(err)
			}
		}
		if name == "a-branch.db" {
			if _, err = db.Exec("INSERT INTO steps VALUES(14,?),(15,?)", step("new", 60), step("newanswer", 68)); err != nil {
				t.Fatal(err)
			}
		}
		if err = db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	r, err := parseAntigravityHub()
	if err != nil || len(r) != 1 {
		t.Fatal(err)
	}
	sessions := ExtractSessions(r[0].Events, "antigravity")
	if len(sessions) != 2 || len(r[0].Events) != 4 || r[0].Events[0].SessionID != "antigravity:z-parent.db" {
		t.Fatal(sessions)
	}
	for _, s := range sessions {
		if s.MessageCount != 2 || s.UserMessageCount != 1 || s.DurationSeconds > 8 {
			t.Fatal(s)
		}
	}
}

func TestV50ReparsesOnlyAffectedSources(t *testing.T) {
	if !scanCacheCompatibleVersionNeedsSourceInvalidation("49", "codex") || scanCacheCompatibleVersionNeedsSourceInvalidation("50", "codex") {
		t.Fatal("codex")
	}
	if !scanCacheCompatibleVersionNeedsCodexPre49Migration("48") || scanCacheCompatibleVersionNeedsCodexPre49Migration("49") {
		t.Fatal("codex pre49 migration trigger")
	}
	if scanCacheCompatibleVersionNeedsSourceInvalidation("48", grokBuildSource) || !scanCacheCompatibleVersionNeedsSourceInvalidation("47", grokBuildSource) || scanCacheCompatibleVersionNeedsSourceInvalidation("44", "opencode") {
		t.Fatal("unexpected invalidation")
	}
}
