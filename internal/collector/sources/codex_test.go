package sources

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestScanCodexFileNormalizesCachedAndReasoningTokens(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	content := "" +
		`{"type":"session_meta","timestamp":"2026-07-25T12:00:00Z","payload":{"id":"session-1","cwd":"/work/decade"}}` + "\n" +
		`{"type":"turn_context","timestamp":"2026-07-25T12:00:01Z","payload":{"model":"gpt-5"}}` + "\n" +
		`{"type":"response_item","timestamp":"2026-07-25T12:00:02Z","payload":{"type":"function_call","name":"mcp__docs__search","call_id":"call-1"}}` + "\n" +
		`{"type":"event_msg","timestamp":"2026-07-25T12:00:03Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100,"cached_input_tokens":60,"output_tokens":40,"reasoning_output_tokens":10,"total_tokens":140},"total_token_usage":{"input_tokens":100,"cached_input_tokens":60,"output_tokens":40,"reasoning_output_tokens":10,"total_tokens":140}}}}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	events, err := scanCodexFile(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("got %d events, want token and MCP events", len(events))
	}

	var tokenEventFound, mcpEventFound bool
	for _, event := range events {
		if event.TotalTokens() > 0 {
			tokenEventFound = true
			if event.Project != "decade" || event.Model != "gpt-5" || event.SessionID != "session-1" {
				t.Fatalf("unexpected token dimensions: %#v", event)
			}
			if event.InputTokens != 40 || event.CachedInputTokens != 60 ||
				event.OutputTokens != 30 || event.ReasoningOutputTokens != 10 {
				t.Fatalf("unexpected normalized token counts: %#v", event)
			}
		}
		if event.MCPCounts["mcp__docs__search"] == 1 {
			mcpEventFound = true
		}
	}
	if !tokenEventFound || !mcpEventFound {
		t.Fatalf("missing token or MCP event: %#v", events)
	}
}
