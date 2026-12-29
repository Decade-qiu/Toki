package agents

import (
	"compress/gzip"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/decade-app/decade/internal/pricing"
)

func TestCodexIndependentRolloutsAndReplay(t *testing.T) {
	root := t.TempDir()
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")
	opts := scanOptions{StateDir: t.TempDir(), AllowPreAggregatedBuckets: true}
	const turn = `{"type":"turn_context","timestamp":"2026-07-25T12:00:01Z","payload":{"model":"gpt-5"}}` + "\n"
	meta := func(id, parent string) string {
		return fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"forked_from_id":%q}}`+"\n", id, parent)
	}
	usage := func(minute, in, out, totalIn, totalOut int) string {
		return fmt.Sprintf(`{"type":"event_msg","timestamp":"2026-07-25T12:%02d:02Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":%d,"output_tokens":%d,"total_tokens":%d},"total_token_usage":{"input_tokens":%d,"output_tokens":%d,"total_tokens":%d}}}}`+"\n", minute, in, out, in+out, totalIn, totalOut, totalIn+totalOut)
	}
	first := func(minute int) string { return usage(minute, 1000, 120, 1000, 120) }
	write := func(dir, name, data string) {
		t.Helper()
		dir = filepath.Join(root, dir)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if dir == filepath.Join(root, "archived_sessions") {
			w := gzip.NewWriter(f)
			if _, err := w.Write([]byte(data)); err != nil {
				t.Fatal(err)
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
		} else if _, err := f.WriteString(data); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int64, full bool) {
		t.Helper()
		opts.FullScan = full
		res, err := ParseCodexDirsWithOptions([]string{root}, opts)
		if err != nil {
			t.Fatal(err)
		}
		b := bucketsFromResult(res)
		if len(b) != 1 || b[0].Model != "gpt-5" || b[0].InputTokens+b[0].OutputTokens != want {
			t.Fatalf("full=%v want %d, got %+v", full, want, b)
		}
	}
	original := meta("a", "") + turn + first(1)
	write("sessions", "a.jsonl", original)
	check(1120, false)
	write("sessions", "b.jsonl", meta("b", "")+turn+first(2))
	check(2240, false)
	extended := original + first(3) + usage(4, 1600, 210, 2600, 330)
	write("sessions", "a.jsonl", extended)
	write("sessions", "child.jsonl", meta("child", "a")+first(5)+turn)
	write("sessions", "fork.jsonl", meta("fork", "b")+turn+first(6))
	write("archived_sessions", "copy.jsonl.gz", extended)
	for _, full := range []bool{false, false, true, false} {
		check(4050, full)
	}
}

func TestHubRequestNamesDoNotDependOnFileOrder(t *testing.T) {
	const neon, named = "Gemini Neon (XHigh)", "Gemini 4 Neon (XHigh)"
	for _, reverse := range []bool{false, true} {
		dir := t.TempDir()
		for i, file := range []string{"a.db", "b.db"} {
			db, err := sql.Open(sqliteDriver, filepath.Join(dir, file))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("CREATE TABLE steps(metadata BLOB); CREATE TABLE gen_metadata(data BLOB)"); err != nil {
				t.Fatal(err)
			}
			add := func(id, model string) {
				t.Helper()
				u := append(cliNumber(1, 1535), cliNumber(2, 1000000)...)
				u = append(u, cliBlob(7, []byte(id))...)
				step := append(cliBlob(1, cliNumber(1, 1797237938)), cliBlob(9, u)...)
				if _, err := db.Exec("INSERT INTO steps VALUES(?)", step); err != nil {
					t.Fatal(err)
				}
				if model != "" {
					gen := cliBlob(1, append(cliBlob(4, u), cliBlob(21, []byte(model))...))
					if _, err := db.Exec("INSERT INTO gen_metadata VALUES(?)", gen); err != nil {
						t.Fatal(err)
					}
				}
			}
			add("copy-no-generator", "")
			if (i == 0) != reverse {
				add("old", neon)
				add("new", named)
				add("ambiguous", "")
			} else {
				add("other", named)
				add("no-generator", "")
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
		}
		res, err := parseAntigravityLocalConversations(dir, "antigravity")
		if err != nil || res == nil {
			t.Fatal(err)
		}
		want := map[string]string{"old": neon, "new": named, "ambiguous": "MODEL_1535", "other": named, "no-generator": named, "copy-no-generator": named}
		var total, cost int64
		if len(res.Entries) != len(want) {
			t.Fatalf("request count = %d", len(res.Entries))
		}
		for _, e := range res.Entries {
			if model := want[e.DedupKey[len("antigravity:request:"):]]; e.Model != model {
				t.Errorf("reverse=%v %s got %q want %q", reverse, e.DedupKey, e.Model, model)
			}
			total += e.InputTokens
			cost += pricing.EstimateCostCents(e.Model, e.InputTokens, 0, 0, 0, 0)
		}
		if total != 6000000 || cost != 1000+pricing.EstimateCostCents("MODEL_1535", 1000000, 0, 0, 0, 0) {
			t.Errorf("reverse=%v tokens=%d cents=%d", reverse, total, cost)
		}
	}
}

func TestCodexLegacyCacheCorrectionNeedsCompleteParse(t *testing.T) {
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "json")
	root := t.TempDir()
	opts := scanOptions{StateDir: t.TempDir(), AllowPreAggregatedBuckets: true}
	dir := filepath.Join(root, "sessions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "a.jsonl")
	const log = `{"type":"session_meta","payload":{"id":"a"}}
{"type":"event_msg","timestamp":"2026-07-25T12:01:02Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100}}}}
`
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	scan := func() BucketPayload {
		t.Helper()
		res, err := ParseCodexDirsWithOptions([]string{root}, opts)
		if err != nil {
			t.Fatal(err)
		}
		b := bucketsFromResult(res)
		if len(b) != 1 || b[0].InputTokens != 100 {
			t.Fatalf("unexpected buckets %+v", b)
		}
		return b[0]
	}
	write(log)
	scan()
	cache := loadLegacyScanCache(opts.StateDir)
	cache.Version = 48
	cache.Files[path].Entries[0].InputTokens = 200
	if err := saveLegacyScanCache(opts.StateDir, cache); err != nil {
		t.Fatal(err)
	}
	write(log + "{partial")
	if scan().PreviousUsage != nil {
		t.Fatal("trusted malformed file")
	}
	cachePath := scanCachePathForOptions(opts)
	before, err := os.Stat(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	if scan().PreviousUsage != nil {
		t.Fatal("trusted cached partial file")
	}
	if after, err := os.Stat(cachePath); err != nil || !os.SameFile(before, after) {
		t.Error("idle scan rewrote JSON cache")
	}
	write(log)
	if old := scan().PreviousUsage; old == nil || old.Input != 200 {
		t.Fatalf("missing correction: %+v", old)
	}
	if scan().PreviousUsage != nil {
		t.Fatal("migration did not finish")
	}
}
