package sources

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/decade-app/decade/internal/agents"
	"github.com/decade-app/decade/internal/analytics"
	"github.com/decade-app/decade/internal/application"
	"github.com/decade-app/decade/internal/collector"
	"github.com/decade-app/decade/internal/store/localfiles"
)

func TestRefreshCorrectsOnlyVerifiedCodexHistory(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DECADE_COLLECTOR_CODEX_DIRS", home)
	t.Setenv("DECADE_COLLECTOR_HOSTNAME", "test-host")
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")
	dir := filepath.Join(home, "sessions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const log = `{"type":"session_meta","payload":{"id":"a","cwd":"/src/demo"}}
{"type":"turn_context","timestamp":"2026-01-01T12:00:01Z","payload":{"model":"gpt-5"}}
{"type":"event_msg","timestamp":"2026-01-01T12:00:02Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":1000,"output_tokens":120},"total_token_usage":{"input_tokens":1000,"output_tokens":120,"total_tokens":1120}}}}
{"type":"event_msg","timestamp":"2026-01-01T12:01:02Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":500,"output_tokens":60},"total_token_usage":{"input_tokens":1000,"output_tokens":120,"total_tokens":1120}}}}
`
	path := filepath.Join(dir, "a.jsonl")
	other := filepath.Join(dir, "other.jsonl")
	write := func(file, contents string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, log)
	write(other, "{}\n")
	store, err := localfiles.New(filepath.Join(root, "usage"))
	if err != nil {
		t.Fatal(err)
	}
	scanner, err := collector.NewScanner(NewAgentLogs(root))
	if err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(root, "snapshot.json")
	service := application.NewService(scanner, store, nil, snapshot)
	refresh := func(want int64) {
		t.Helper()
		if _, err := service.Refresh(t.Context()); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		var s analytics.Snapshot
		if err := json.Unmarshal(data, &s); err != nil {
			t.Fatal(err)
		}
		if got := s.Periods["all"].Totals.Total; got != want {
			t.Fatalf("snapshot total = %d want %d", got, want)
		}
	}
	refresh(1120)
	// Simulate a v48 parser that counted the second status report.
	db, err := sql.Open("sqlite3", filepath.Join(root, "collector", "scan-cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var raw []byte
	if err := db.QueryRow("SELECT entries_json FROM scan_files WHERE path=?", path).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var entries []agents.TokenEntry
	if err := json.Unmarshal(raw, &entries); err != nil || len(entries) != 1 {
		t.Fatalf("entries %s: %v", raw, err)
	}
	duplicate := entries[0]
	duplicate.InputTokens, duplicate.OutputTokens, duplicate.DedupKey = 500, 60, "old-status"
	entries = append(entries, duplicate)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	encode := func(v any) []byte {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	exec("UPDATE scan_files SET entries_json=? WHERE path=?", encode(entries), path)
	exec("UPDATE scan_source_snapshots SET buckets_json=? WHERE source='codex'", encode(agents.AggregateToBuckets(entries)))
	exec("UPDATE scan_cache_meta SET value='48' WHERE key='version'")
	buckets := agents.AggregateToBuckets(entries)
	buckets[0].Hostname = "test-host"
	foreign := buckets[0]
	foreign.Hostname = "other-host"
	history := buckets[0]
	history.BucketStart = "2025-11-10T01:00:00Z"
	events, err := convertAgentResult(agents.Result{Buckets: append(buckets, foreign, history)})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Merge(t.Context(), events); err != nil {
		t.Fatal(err)
	}
	const preserved = 2 * 1680
	// Neither a missing file nor a failed compressed read permits lowering history.
	if err := os.Rename(other, other+".hidden"); err != nil {
		t.Fatal(err)
	}
	refresh(preserved + 1680)
	if err := os.Rename(other+".hidden", other); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "bad.jsonl.gz")
	write(bad, "broken gzip")
	refresh(preserved + 1680)
	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}
	refresh(preserved + 1120)
	refresh(preserved + 1120)
}
