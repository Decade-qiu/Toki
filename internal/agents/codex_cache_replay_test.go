package agents

import (
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexReplayMergesIntoSurvivingAncestor(t *testing.T) {
	entry := func(id, parent string, inherited bool) TokenEntry {
		return TokenEntry{Source: "codex", Model: "gpt-5", CodexReplayFingerprint: "match",
			CodexRolloutKey: codexRolloutKey("/home", id), CodexParentRolloutKey: codexRolloutKey("/home", parent),
			CodexInheritedReplay: inherited}
	}
	root := entry("root", "", false)
	root.CodexReplayFingerprint = "other"
	ancestor := entry("a", "root", true)
	middle := entry("b", "a", false)
	leaf := entry("c", "b", true)
	leaf.Model = "unknown"
	leaf.Skills = []string{"review"}
	leaf.SkillCounts = map[string]int{"review": 2}
	leaf.MCPCounts = map[string]int{"github": 3}
	for _, rows := range [][]TokenEntry{{root, ancestor, middle, leaf}, {leaf, middle, ancestor, root}} {
		got := dedupeCodexInheritedReplay(rows)
		if len(got) != 2 {
			t.Fatal(got)
		}
		var survivor TokenEntry
		for _, e := range got {
			if e.CodexRolloutKey == ancestor.CodexRolloutKey {
				survivor = e
			}
		}
		if len(survivor.Skills) != 1 || survivor.Skills[0] != "review" || survivor.SkillCounts["review"] != 2 || survivor.MCPCounts["github"] != 3 {
			t.Fatalf("lost descendant counts: %+v", survivor)
		}
	}
}

func TestCodexMalformedArchiveDoesNotBlockMigrationOrCacheHits(t *testing.T) {
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")
	root := t.TempDir()
	opts := scanOptions{StateDir: t.TempDir(), AllowPreAggregatedBuckets: true}
	dir := filepath.Join(root, "sessions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const good = `{"type":"event_msg","timestamp":"2026-07-25T12:01:02Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100}}}}
`
	const bad = `{"type":"event_msg","timestamp":"2026-07-25T13:01:02Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":50}}}}
{broken
`
	path := filepath.Join(dir, "a.jsonl")
	if err := os.WriteFile(path, []byte(good), 0600); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dir, "b.jsonl.gz")
	writeArchive := func(contents string) {
		t.Helper()
		f, err := os.Create(archive)
		if err != nil {
			t.Fatal(err)
		}
		w := gzip.NewWriter(f)
		if _, err := w.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	writeArchive(bad)
	scan := func() []BucketPayload {
		t.Helper()
		r, err := ParseCodexDirsWithOptions([]string{root}, opts)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Buckets) != 2 {
			t.Fatal(r.Buckets)
		}
		return r.Buckets
	}
	old := scan()
	db, err := sql.Open(sqliteDriver, scanCachePathForOptions(opts))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := range old {
		old[i].InputTokens *= 2
	}
	data, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE scan_source_snapshots SET buckets_json=? WHERE source='codex'; UPDATE scan_cache_meta SET value='48' WHERE key='version'", data); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		for _, b := range scan() {
			switch b.InputTokens {
			case 100:
				if b.PreviousUsage == nil || b.PreviousUsage.Input != 200 {
					t.Error("healthy bucket was not corrected")
				}
			case 50:
				if b.PreviousUsage != nil {
					t.Error("trusted a malformed file")
				}
			default:
				t.Fatalf("unexpected bucket: %+v", b)
			}
		}
	}
	check()
	readStamp := func() int64 {
		t.Helper()
		var stamp int64
		if err := db.QueryRow("SELECT updated_at_ns FROM scan_source_snapshots WHERE source='codex'").Scan(&stamp); err != nil {
			t.Fatal(err)
		}
		return stamp
	}
	updated := readStamp()
	check()
	if readStamp() != updated {
		t.Fatal("idle scan rewrote snapshot")
	}
	// Force a fresh aggregation with the malformed file served from cache.
	if err := os.WriteFile(path, []byte(good+"{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	check()

	// A new incomplete file never contributed to v48. Once the affected
	// archive is repaired, the outstanding correction must be released.
	if err := os.WriteFile(filepath.Join(dir, "new.jsonl"), []byte("{partial"), 0600); err != nil {
		t.Fatal(err)
	}
	writeArchive(strings.ReplaceAll(bad, "{broken", `{"repaired":"longer than the original record"}`))
	for _, b := range scan() {
		if b.InputTokens == 50 && (b.PreviousUsage == nil || b.PreviousUsage.Input != 100) {
			t.Error("missed correction after repair")
		}
	}
	var pending int
	if err := db.QueryRow("SELECT count(*) FROM scan_cache_meta WHERE key=?", codexMigrationKey).Scan(&pending); err != nil || pending != 0 {
		t.Fatalf("migration pending=%d, err=%v", pending, err)
	}
}
