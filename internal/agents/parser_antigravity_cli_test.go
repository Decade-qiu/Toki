package agents

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

func cliNumber(n protowire.Number, v uint64) []byte {
	return protowire.AppendVarint(protowire.AppendTag(nil, n, protowire.VarintType), v)
}

func cliBlob(n protowire.Number, b []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(nil, n, protowire.BytesType), b)
}

func cliLegacyGenerator() []byte {
	usage := append(cliNumber(1, 42), cliNumber(2, 9)...)
	chat := append(cliBlob(4, usage), cliBlob(9, cliBlob(4, cliNumber(1, 1797237938)))...)
	chat = append(chat, cliBlob(19, []byte("gemini-pro-default"))...)
	return cliBlob(1, chat)
}

func TestAntigravityCLIUsage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")
	dir := filepath.Join(home, ".gemini", "antigravity-cli", "conversations")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}

	// agy stores the timestamp on the step. The generator row repeats
	// the usage and supplies the display name, but has no legacy timestamp.
	const model = "Claude Sonnet 4.6 (Thinking)"
	stamp := cliBlob(1, cliNumber(1, 1797237938))
	usage := append(cliNumber(1, 1401), cliNumber(2, 100)...)
	usage = append(usage, cliNumber(3, 60)...)
	usage = append(usage, cliNumber(5, 200)...)
	usage = append(usage, cliNumber(6, 30)...)
	usage = append(usage, cliBlob(7, []byte("shared-request"))...)
	usage = append(usage, cliNumber(9, 20)...)
	usage = append(usage, cliNumber(10, 40)...)
	gen := cliBlob(1, append(cliBlob(4, usage), cliBlob(21, []byte(model))...))
	step := append(stamp, cliBlob(9, usage)...)
	opts := scanOptions{StateDir: t.TempDir(), AllowPreAggregatedBuckets: true}
	var oldFiles []scanFile
	for _, name := range []string{"a-fork.db", "z-original.db"} {
		path := filepath.Join(dir, name)
		db, err := sql.Open(sqliteDriver, path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("CREATE TABLE steps(step_type INTEGER, metadata BLOB)"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("INSERT INTO steps VALUES(14, ?), (15, ?)", stamp, step); err != nil {
			t.Fatal(err)
		}
		// The fork sorts first and has no generator metadata. The original
		// also contains a valid legacy row that must not be counted alongside steps.
		if name == "z-original.db" {
			if _, err := db.Exec("CREATE TABLE gen_metadata(idx INTEGER PRIMARY KEY, data BLOB)"); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("INSERT INTO gen_metadata(data) VALUES(?), (?)", gen, cliLegacyGenerator()); err != nil {
				t.Fatal(err)
			}
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		oldFiles = append(oldFiles, scanFile{Path: path, Parse: func() (*ParseResult, error) {
			return &ParseResult{CacheState: json.RawMessage(`"ag-cli-v3"`)}, nil
		}})
	}
	// Prime both the file cache and aggregate snapshot with the old empty result.
	if _, err := parseSourceFilesWithAggregatedCache("antigravity-cli", oldFiles, opts, dedupeTokenEntriesByKey); err != nil {
		t.Fatal(err)
	}
	for _, full := range []bool{false, false, true} {
		opts.FullScan = full
		result, err := ParseAntigravityCLIWithOptions(opts)
		if err != nil {
			t.Fatal(err)
		}
		buckets := bucketsFromResult(result)
		if len(buckets) != 1 {
			t.Fatalf("full=%v: expected one CLI bucket, got %+v", full, buckets)
		}
		b := buckets[0]
		if b.Source != "antigravity-cli" || b.Project != b.Source || b.Model != model || b.ModelID != "MODEL_1401" || b.BucketStart != "2026-12-14T08:30:00Z" ||
			b.InputTokens != 100 || b.OutputTokens != 40 || b.ReasoningOutputTokens != 20 || b.CachedInputTokens != 200 || b.CacheCreationInputTokens != 30 {
			t.Fatalf("full=%v: unexpected CLI bucket %+v", full, b)
		}
	}
}

func TestAntigravityCLILegacyGenerator(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open(sqliteDriver, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE gen_metadata(idx INTEGER PRIMARY KEY, data BLOB)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO gen_metadata(data) VALUES(?)", cliLegacyGenerator()); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := parseAntigravityCLIDB(path, "legacy")
	if err != nil || len(entries) != 1 || entries[0].Model != "Gemini 3.1 Pro (High)" || entries[0].InputTokens != 42 || entries[0].OutputTokens != 9 {
		t.Fatalf("legacy CLI usage: %+v, %v", entries, err)
	}
}

func TestAntigravityCLILegacyTimestamp(t *testing.T) {
	// A repeated scalar takes its last value. The first timestamp itself
	// looks like a varint tag if the decoder forgets to advance past it.
	stamp := append(cliNumber(1, 1797237936), cliNumber(1, 1797237938)...)
	if got := parseTime(cliBlob(4, stamp)); got != 1797237938 {
		t.Fatalf("legacy timestamp = %d", got)
	}
}

func TestAntigravityCLIActiveStepsWithoutGenerator(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")
	dir := filepath.Join(home, ".gemini", "antigravity-cli", "conversations")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "active.db")
	db, err := sql.Open(sqliteDriver, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("PRAGMA journal_mode=WAL; CREATE TABLE steps(metadata BLOB)"); err != nil {
		t.Fatal(err)
	}
	// New requests can arrive in the WAL before a model name is available.
	opts := scanOptions{StateDir: t.TempDir(), AllowPreAggregatedBuckets: true}
	for i, id := range []string{"first", "second"} {
		usage := append(cliNumber(1, 123), cliNumber(2, 50)...)
		usage = append(usage, cliBlob(7, []byte(id))...)
		step := append(cliBlob(1, cliNumber(1, 1797237938)), cliBlob(9, usage)...)
		if _, err := db.Exec("INSERT INTO steps VALUES(?)", step); err != nil {
			t.Fatal(err)
		}
		result, err := ParseAntigravityCLIWithOptions(opts)
		if err != nil {
			t.Fatal(err)
		}
		buckets := bucketsFromResult(result)
		if len(buckets) != 1 || buckets[0].Model != "MODEL_123" || buckets[0].InputTokens != int64(i+1)*50 {
			t.Fatalf("after %s request: unexpected CLI usage %+v", id, buckets)
		}
	}
	// A checkpoint alone can leave the database in WAL mode.
	if _, err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE); PRAGMA journal_mode=DELETE"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseAntigravityCLIWithOptions(opts); err != nil {
		t.Fatal(err)
	}
	cache, err := openScanCacheStore(opts.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	var state string
	if err := cache.db.QueryRow("SELECT parser_state_json FROM scan_files WHERE path = ?", path).Scan(&state); err != nil || state != antigravityCLICacheState {
		t.Fatalf("after checkpoint: state = %q, err = %v", state, err)
	}

	// A different conversation now supplies the name for both cached
	// requests. On the next scan that conversation will also be cached.
	other, err := sql.Open(sqliteDriver, filepath.Join(dir, "other.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Exec("CREATE TABLE steps(metadata BLOB); CREATE TABLE gen_metadata(data BLOB)"); err != nil {
		t.Fatal(err)
	}
	usage := append(cliNumber(1, 123), cliNumber(2, 25)...)
	step := append(cliBlob(1, cliNumber(1, 1797237938)), cliBlob(9, usage)...)
	const model = "Gemini 4 Neon (XHigh)"
	gen := cliBlob(1, append(cliBlob(4, usage), cliBlob(21, []byte(model))...))
	if _, err := other.Exec("INSERT INTO steps VALUES(?); INSERT INTO gen_metadata VALUES(?)", step, gen); err != nil {
		t.Fatal(err)
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
	for _, aggregate := range []bool{true, false} {
		opts.AllowPreAggregatedBuckets = aggregate
		result, err := ParseAntigravityCLIWithOptions(opts)
		if err != nil {
			t.Fatal(err)
		}
		buckets := bucketsFromResult(result)
		if len(buckets) != 1 || buckets[0].Model != model || buckets[0].InputTokens != 125 {
			t.Fatalf("aggregate=%v: expected one named CLI bucket, got %+v", aggregate, buckets)
		}
	}
}
