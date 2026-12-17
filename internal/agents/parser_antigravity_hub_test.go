package agents

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

func TestAntigravityHubLocalUsage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DECADE_COLLECTOR_ENABLE_ANTIGRAVITY_RPC_USAGE", "")
	dir := filepath.Join(home, ".gemini", "antigravity", "conversations")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	number := func(n protowire.Number, v uint64) []byte {
		return protowire.AppendVarint(protowire.AppendTag(nil, n, protowire.VarintType), v)
	}
	blob := func(n protowire.Number, b []byte) []byte {
		return protowire.AppendBytes(protowire.AppendTag(nil, n, protowire.BytesType), b)
	}
	stamp := blob(1, number(1, 1797237938))
	usage := append(number(1, 1535), number(2, 2127)...)
	usage = append(usage, number(3, 501)...)
	usage = append(usage, number(5, 19037)...)
	usage = append(usage, number(9, 139)...)
	usage = append(usage, number(10, 362)...)
	step := func(id string) []byte { return append(stamp, blob(9, append(usage, blob(7, []byte(id))...))...) }
	const name = "Gemini 4 Neon (XHigh)"
	gen := blob(1, append(blob(4, usage), blob(21, []byte(name))...))
	for _, file := range []string{"original.db", "fork.db"} {
		db, err := sql.Open(sqliteDriver, filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("CREATE TABLE steps(metadata BLOB); CREATE TABLE gen_metadata(data BLOB)"); err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("INSERT INTO steps VALUES (?), (?), (?)", step("shared"), step(file), stamp); err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("INSERT INTO gen_metadata VALUES (?)", gen); err != nil {
			t.Fatal(err)
		}
		if err = db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		results, err := ParseAntigravityWithOptions(scanOptions{FullScan: true})
		if err != nil || len(results) != 1 || len(results[0].Entries) != 3 {
			t.Fatalf("expected three unique requests, got %v, %v", results, err)
		}
		for _, e := range results[0].Entries {
			if e.Source != "antigravity" || e.Model != name || e.Timestamp.Unix() != 1797237938 || e.InputTokens != 2127 || e.CachedInputTokens != 19037 || e.OutputTokens != 362 || e.ReasoningOutputTokens != 139 {
				t.Fatalf("unexpected entry %+v", e)
			}
		}
	}
	if _, ok := parseHubStep(blob(9, usage)); ok {
		t.Fatal("accepted missing timestamp")
	}
	if _, ok := parseHubStep(append(stamp, 0x4a, 0xff)); ok {
		t.Fatal("accepted truncated usage")
	}
}
