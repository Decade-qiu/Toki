package agents

import (
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

func TestGrokBuildAgentHostSessionAndLog(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND", "sqlite")

	root := filepath.Join(home, ".grok")
	daemon := filepath.Join(root, "agent-host-daemon")
	sessionID := "c316c4ee-55f1-4b65-869d-f6c045edda84"
	turnID := "a0ef0707-9226-4a33-a0aa-d58f69c255de"
	sessionDir := filepath.Join(daemon, "sessions", sessionID)
	if err := os.MkdirAll(sessionDir, 0o700); err != nil {
		t.Fatal(err)
	}

	userJSON := []byte(`{"role":"user","content":[{"type":"text","text":"<timestamp>Thursday, Dec 24, 2026, 11:20 AM (UTC+8)</timestamp>\nhello"}],"id":"user-1"}`)
	assistantJSON := []byte(`{"role":"assistant","id":"asst-1","content":[{"type":"text","text":"hi"}],"providerOptions":{"cursor":{"modelProviderMessageId":"asst-1"}}}`)
	toolJSON := []byte(`{"role":"tool","id":"tool-1","content":[{"type":"tool-result","toolName":"Read","result":"ok"}]}`)
	userHash := sha256.Sum256(userJSON)
	assistantHash := sha256.Sum256(assistantJSON)
	toolHash := sha256.Sum256(toolJSON)

	turnBody := protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), userHash[:])
	turnBody = protowire.AppendBytes(protowire.AppendTag(turnBody, 2, protowire.BytesType), assistantHash[:])
	turnBody = protowire.AppendBytes(protowire.AppendTag(turnBody, 2, protowire.BytesType), toolHash[:])
	turnBody = protowire.AppendBytes(protowire.AppendTag(turnBody, 3, protowire.BytesType), []byte(turnID))
	timing := protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), []byte(turnID))
	timing = protowire.AppendVarint(protowire.AppendTag(timing, 3, protowire.VarintType), 1798082436760)
	timing = protowire.AppendVarint(protowire.AppendTag(timing, 4, protowire.VarintType), 1798082802453)
	turnBody = protowire.AppendBytes(protowire.AppendTag(turnBody, 17, protowire.BytesType), timing)
	turnBlob := protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), turnBody)
	turnHash := sha256.Sum256(turnBlob)

	rootJSON, err := json.Marshal(map[string]any{
		"version":  1,
		"lastTurn": hex.EncodeToString(turnHash[:]),
		"turns":    []int{0, 1},
		"body":     []int{0, 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	rootBlob := make([]byte, 4+len(rootJSON))
	binary.LittleEndian.PutUint32(rootBlob[:4], uint32(len(rootJSON)))
	copy(rootBlob[4:], rootJSON)
	rootHash := sha256.Sum256(rootBlob)

	dbPath := filepath.Join(sessionDir, "session.sqlite")
	db, err := sql.Open(sqliteDriver, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value BLOB); CREATE TABLE cursorDiskKV (key TEXT PRIMARY KEY, value BLOB);`); err != nil {
		t.Fatal(err)
	}
	manifest, _ := json.Marshal(map[string]any{
		"sessionId":           sessionID,
		"createdAtMs":         1798082432884,
		"latestRootBlobIdHex": hex.EncodeToString(rootHash[:]),
		"listHeads":           map[string]int{"turns": 1, "prompt": 3, "archives": 0},
	})
	if _, err := db.Exec(`INSERT INTO ItemTable(key, value) VALUES (?, ?)`, "agentHost:sessionManifest", manifest); err != nil {
		t.Fatal(err)
	}
	insert := func(key string, value []byte) {
		t.Helper()
		if _, err := db.Exec(`INSERT INTO cursorDiskKV(key, value) VALUES (?, ?)`, key, value); err != nil {
			t.Fatal(err)
		}
	}
	insert("agentKv:blob:"+hex.EncodeToString(userHash[:]), userJSON)
	insert("agentKv:blob:"+hex.EncodeToString(assistantHash[:]), assistantJSON)
	insert("agentKv:blob:"+hex.EncodeToString(toolHash[:]), toolJSON)
	insert("agentKv:blob:"+hex.EncodeToString(turnHash[:]), turnBlob)
	insert("agentKv:blob:"+hex.EncodeToString(rootHash[:]), rootBlob)
	insert("agentHost:prompt:000000000000", userHash[:])
	insert("agentHost:prompt:000000000001", assistantHash[:])
	insert("agentHost:prompt:000000000002", toolHash[:])
	insert("agentHost:turns:000000000000", turnHash[:])
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	meta, _ := json.Marshal(map[string]any{
		"sessionId":      sessionID,
		"createdAtMs":    1798082432884,
		"updatedAtMs":    1798082802453,
		"workspacePaths": []string{"/Users/qzj/Desktop/Development/Mac-App/Decade"},
	})
	if err := os.WriteFile(filepath.Join(sessionDir, "meta.json"), meta, 0o600); err != nil {
		t.Fatal(err)
	}

	dataDB, err := sql.Open(sqliteDriver, filepath.Join(daemon, "data.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dataDB.Exec(`CREATE TABLE cursorDiskKV (key TEXT PRIMARY KEY, value BLOB);`); err != nil {
		t.Fatal(err)
	}
	modelBlob := protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), []byte("grok-4.7"))
	if _, err := dataDB.Exec(`INSERT INTO cursorDiskKV(key, value) VALUES (?, ?)`, "agentHostDaemon:requestedModel:"+sessionID, modelBlob); err != nil {
		t.Fatal(err)
	}
	if err := dataDB.Close(); err != nil {
		t.Fatal(err)
	}

	log := "" +
		"[agent-harness] RunInference invocation=" + turnID + "-0-jdsw\n" +
		"2026-12-24T03:20:39.770Z DEBUG Setting token details for client token ring meta={modelName: \"grok-4.7\", usedTokens: 19008, maxTokens: 256000, inputTokens: 18723, outputTokens: 285, cacheReadTokens: 7680, cacheWriteTokens: 0}\n" +
		"[agent-harness] RunInference invocation=" + turnID + "-1-vbd0\n" +
		"2026-12-24T03:20:42.942Z DEBUG Setting token details for client token ring meta={modelName: \"grok-4.7\", usedTokens: 26229, maxTokens: 256000, inputTokens: 25827, outputTokens: 402, cacheReadTokens: 18688, cacheWriteTokens: 12}\n"
	if err := os.WriteFile(filepath.Join(daemon, "daemon.log"), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}

	opts := scanOptions{scanCachePathOverride: filepath.Join(home, "cache.db")}
	res, err := ParseGrokBuildWithOptions([]string{root}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 2 {
		t.Fatalf("entries = %d, want 2: %+v", len(res.Entries), res.Entries)
	}
	first := res.Entries[0]
	if first.Source != grokBuildSource || first.Model != "grok-4.7" || first.Project != "Decade" {
		t.Fatalf("unexpected first entry: %+v", first)
	}
	if first.InputTokens != 18723-7680 || first.CachedInputTokens != 7680 || first.OutputTokens != 285 {
		t.Fatalf("unexpected first tokens: %+v", first)
	}
	second := res.Entries[1]
	if second.InputTokens != 25827-18688 || second.CacheCreationInputTokens != 12 || second.OutputTokens != 402 {
		t.Fatalf("unexpected second tokens: %+v", second)
	}
	if len(res.Sessions) != 1 || res.Sessions[0].UserMessageCount != 1 {
		t.Fatalf("unexpected sessions: %+v", res.Sessions)
	}
	if res.Sessions[0].Project != "Decade" {
		t.Fatalf("session project = %q", res.Sessions[0].Project)
	}
}

func TestGrokBuildDisplayTimestamp(t *testing.T) {
	got := grokBuildParseDisplayTimestamp("Thursday, Dec 24, 2026, 11:20 AM (UTC+8)")
	want := time.Date(2026, 12, 24, 3, 20, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("timestamp = %s, want %s", got, want)
	}
}
