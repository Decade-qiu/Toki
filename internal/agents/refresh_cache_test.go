package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRefreshCodexAppendMatchesFullHistory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")
	opts := scanOptions{scanCachePathOverride: filepath.Join(root, "cache.db")}
	dir := filepath.Join(root, "sessions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "rollout.jsonl")
	const original = `{"type":"session_meta","timestamp":"2026-07-25T12:00:00Z","payload":{"id":"session-1","cwd":"/work/decade"}}
{"type":"turn_context","timestamp":"2026-07-25T12:00:01Z","payload":{"model":"gpt-5"}}
{"type":"event_msg","timestamp":"2026-07-25T12:00:03Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100,"cached_input_tokens":60,"output_tokens":40,"reasoning_output_tokens":10,"total_tokens":140},"total_token_usage":{"input_tokens":100,"cached_input_tokens":60,"output_tokens":40,"reasoning_output_tokens":10,"total_tokens":140}}}}
`
	const more = `{"type":"event_msg","timestamp":"2026-07-25T12:31:00Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15},"total_token_usage":{"input_tokens":110,"cached_input_tokens":60,"output_tokens":45,"reasoning_output_tokens":10,"total_tokens":155}}}}
`
	scan := func(full bool) []TokenEntry {
		opts.FullScan = full
		r, err := ParseCodexDirsWithOptions([]string{root}, opts)
		if err != nil {
			t.Fatal(err)
		}
		return r.Entries
	}
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if first := scan(false); len(first) != 1 || !reflect.DeepEqual(first, scan(false)) {
		t.Fatal("unchanged history differs")
	}
	if err := os.WriteFile(path, []byte(original+more), 0600); err != nil {
		t.Fatal(err)
	}
	incremental := scan(false)
	if len(incremental) != 2 || !reflect.DeepEqual(incremental, scan(true)) {
		t.Fatalf("append differs from reparse: %+v", incremental)
	}
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if len(scan(false)) != 1 {
		t.Fatal("truncation retained stale usage")
	}
}

func TestRefreshSkipsUnchangedAndRebuildBypassesCache(t *testing.T) {
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")
	dir := t.TempDir()
	opts := scanOptions{scanCachePathOverride: filepath.Join(dir, "cache.db")}
	path := filepath.Join(dir, "opencode.db")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	check := func(fingerprint string, full bool, want int) {
		t.Helper()
		file := openCodeScanFile(path, nil, fingerprint)
		file.Parse = func() (*ParseResult, error) {
			calls++
			key, _ := json.Marshal(fingerprint)
			return &ParseResult{CacheState: key, Entries: []TokenEntry{{Source: openCodeSource, InputTokens: 10}}}, nil
		}
		opts.FullScan = full
		r, err := parseSourceFilesWithCache(openCodeSource, []scanFile{file}, opts)
		if err != nil || calls != want || len(r.Entries) != 1 || r.Entries[0].InputTokens != 10 {
			t.Fatalf("calls=%d want=%d result=%v err=%v", calls, want, r, err)
		}
	}
	check("a", false, 1)
	check("a", false, 1)
	check("b", false, 2)
	check("b", true, 3)
	if err := os.WriteFile(path+"-wal", []byte("pending"), 0600); err != nil {
		t.Fatal(err)
	}
	check("b", false, 4)
}
