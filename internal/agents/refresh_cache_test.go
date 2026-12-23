package agents

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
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

func TestAggregatedScanCacheSkipsUnusedColumnsAndTracksMutations(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")
	cacheDB := filepath.Join(root, "cache.db")
	opts := scanOptions{
		scanCachePathOverride:     cacheDB,
		SkipAutonomyEvents:        true,
		SkipEditLines:             true,
		AllowPreAggregatedBuckets: true,
	}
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
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}

	first, err := ParseCodexDirsWithOptions([]string{root}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Entries) != 0 || len(first.Events) != 0 || len(first.EditLines) != 0 || len(first.Buckets) != 1 {
		t.Fatalf("unexpected first aggregated result: entries=%d events=%d editLines=%d buckets=%d",
			len(first.Entries), len(first.Events), len(first.EditLines), len(first.Buckets))
	}

	// Corrupt events_json in scan_files to prove aggregated cache hit never reads it.
	db, err := sql.Open(sqliteDriver, cacheDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE scan_files SET events_json = 'not-json' WHERE source = 'codex'`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()

	second, err := ParseCodexDirsWithOptions([]string{root}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Buckets, second.Buckets) || !reflect.DeepEqual(first.Sessions, second.Sessions) {
		t.Fatalf("aggregated cache hit mismatch:\nfirst=%+v\nsecond=%+v", first, second)
	}

	// Restore valid events_json before testing incremental append + snapshot refresh.
	fullOpts := opts
	fullOpts.FullScan = true
	fullRes, err := ParseCodexDirsWithOptions([]string{root}, fullOpts)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Buckets, AggregateToBuckets(fullRes.Entries)) {
		t.Fatalf("full scan buckets differ from aggregated cache")
	}

	// Populate snapshot again, then append to file.
	if _, err := ParseCodexDirsWithOptions([]string{root}, opts); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(original+more), 0600); err != nil {
		t.Fatal(err)
	}
	appended, err := ParseCodexDirsWithOptions([]string{root}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(appended.Buckets) != 2 {
		t.Fatalf("expected 2 buckets after append, got %d", len(appended.Buckets))
	}
	fullAfterAppend, err := ParseCodexDirsWithOptions([]string{root}, fullOpts)
	if err != nil {
		t.Fatal(err)
	}
	// AggregateToBuckets iterates a map. Compare these two distinct half-hours
	// in timestamp order, independent of the cache and map traversal orders.
	want := AggregateToBuckets(fullAfterAppend.Entries)
	for _, rows := range [][]BucketPayload{appended.Buckets, want} {
		sort.Slice(rows, func(i, j int) bool { return rows[i].BucketStart < rows[j].BucketStart })
	}
	if !reflect.DeepEqual(appended.Buckets, want) {
		t.Fatalf("appended aggregated buckets differ from full scan: got %+v, want %+v", appended.Buckets, want)
	}
}
