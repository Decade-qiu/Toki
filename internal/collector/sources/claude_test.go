package sources

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestScanClaudeFileExtractsUsageWithoutContent(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "session.jsonl")
	line := `{"type":"assistant","uuid":"local-1","sessionId":"session-1","timestamp":"2026-07-25T12:00:00Z","cwd":"/work/decade","message":{"id":"msg-1","model":"claude-sonnet-4","usage":{"input_tokens":12,"output_tokens":8,"cache_read_input_tokens":100,"cache_creation_input_tokens":20,"reasoning_output_tokens":2},"content":[{"type":"text","text":"private answer must not be stored"},{"type":"tool_use","name":"Skill","input":{"skill":"review"}},{"type":"tool_use","name":"mcp__github__search","input":{}}]}}`
	if err := os.WriteFile(path, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	events, err := scanClaudeFile(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	event := events[0]
	if event.EventID != "claude-code:msg-1" {
		t.Fatalf("event ID = %q", event.EventID)
	}
	if event.Project != "decade" || event.Model != "claude-sonnet-4" {
		t.Fatalf("unexpected dimensions: %#v", event)
	}
	if event.InputTokens != 12 || event.OutputTokens != 8 ||
		event.CachedInputTokens != 100 || event.CacheCreationInputTokens != 20 ||
		event.ReasoningOutputTokens != 2 {
		t.Fatalf("unexpected token counts: %#v", event)
	}
	if event.SkillCounts["review"] != 1 {
		t.Fatalf("skill counts = %#v", event.SkillCounts)
	}
	if event.MCPCounts["mcp__github__search"] != 1 {
		t.Fatalf("MCP counts = %#v", event.MCPCounts)
	}
}
