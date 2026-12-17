package agents

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

// Hub stores a copy of the earlier steps when a conversation branches.
// Deduplicate across databases, not just within each conversation.
func parseAntigravityHub() ([]*ParseResult, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(home, ".gemini", "antigravity", "conversations")
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names := make(map[string]string)
	var entries []TokenEntry
	var originals, branches []SessionEvent
	for _, f := range files {
		if !f.Type().IsRegular() || filepath.Ext(f.Name()) != ".db" {
			continue
		}
		conv, err := readHubConversation(filepath.Join(dir, f.Name()), names)
		if err != nil {
			logf("  antigravity: read conversation: %v", err)
			continue
		}
		entries = append(entries, conv.entries...)
		if conv.branch {
			branches = append(branches, conv.events...)
		} else {
			originals = append(originals, conv.events...)
		}
	}
	if len(entries)+len(originals)+len(branches) == 0 {
		return nil, nil
	}
	for i := range entries {
		if name := names[entries[i].Model]; name != "" {
			entries[i].Model = name
		}
	}
	// A branch replays the original message IDs. Give the original conversation
	// priority even when its file sorts after a fork. A pure copy adds no session.
	seen := make(map[string]bool)
	events := make([]SessionEvent, 0, len(originals)+len(branches))
	for _, group := range [][]SessionEvent{originals, branches} {
		for _, e := range group {
			if e.EventID != "" {
				if seen[e.EventID] {
					continue
				}
				seen[e.EventID] = true
			}
			events = append(events, e)
		}
	}
	return []*ParseResult{{Entries: dedupeTokenEntriesByKey(entries), Events: events}}, nil
}

type hubConversation struct {
	entries []TokenEntry
	events  []SessionEvent
	branch  bool
}

func readHubConversation(path string, names map[string]string) (*hubConversation, error) {
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}
	db, err := sql.Open(sqliteDriver, uri.String())
	if err != nil {
		return nil, err
	}
	defer db.Close()
	conv := &hubConversation{}
	// Older databases can lack parent_references or step_type.
	_ = db.QueryRow("SELECT EXISTS(SELECT 1 FROM parent_references)").Scan(&conv.branch)
	rows, err := db.Query("SELECT step_type, metadata FROM steps WHERE metadata IS NOT NULL")
	if err != nil {
		rows, err = db.Query("SELECT 0, metadata FROM steps WHERE metadata IS NOT NULL")
		if err != nil {
			return nil, err
		}
	}
	defer rows.Close()
	session := "antigravity:" + filepath.Base(path)
	missing := make(map[string]bool)
	for rows.Next() {
		var data sql.RawBytes
		var kind int
		if err := rows.Scan(&kind, &data); err != nil {
			return nil, err
		}
		entry, ok := parseHubStep(data)
		// User input (14) and planner response (15) are conversational
		// messages. Tool steps and internal summaries are not messages.
		if kind == 14 || kind == 15 || (kind == 0 && ok) {
			if ts := hubTime(data); !ts.IsZero() {
				role := "assistant"
				if kind == 14 {
					role = "user"
				}
				id := string(hubBytes(data, 12))
				if id == "" && ok {
					id = entry.DedupKey
				}
				conv.events = append(conv.events, SessionEvent{Source: "antigravity", Project: "antigravity", SessionID: session, EventID: id, Timestamp: ts, Role: role})
			}
		}
		if !ok {
			continue
		}
		conv.entries = append(conv.entries, entry)
		if names[entry.Model] == "" {
			missing[entry.Model] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(missing) == 0 {
		return conv, nil
	}

	// Only use generator metadata to resolve display names. Some steps have
	// no generator row, and the two tables describe overlapping usage.
	models, err := db.Query("SELECT data FROM gen_metadata")
	if err != nil {
		return conv, nil
	}
	defer models.Close()
	for len(missing) > 0 && models.Next() {
		var data sql.RawBytes
		if err := models.Scan(&data); err != nil {
			return nil, err
		}
		chat := hubBytes(data, 1)
		id := hubModelID(hubBytes(chat, 4))
		name := hubBytes(chat, 21)
		if missing[id] && len(name) > 0 {
			names[id] = string(name)
			delete(missing, id)
		}
	}
	return conv, models.Err()
}

func hubModelID(usage []byte) string {
	return "MODEL_" + strconv.FormatUint(hubNumber(usage, 1), 10)
}

func hubTime(data []byte) time.Time {
	created := hubBytes(data, 1)
	sec := int64(hubNumber(created, 1))
	ns := int64(hubNumber(created, 2))
	if sec <= 0 || sec > 253402300799 || ns < 0 || ns >= 1e9 {
		return time.Time{}
	}
	return time.Unix(sec, ns).UTC()
}

func parseHubStep(data []byte) (TokenEntry, bool) {
	usage := hubBytes(data, 9)
	if len(usage) == 0 {
		return TokenEntry{}, false
	}
	ts := hubTime(data)
	input, output, cached := int64(hubNumber(usage, 2)), int64(hubNumber(usage, 3)), int64(hubNumber(usage, 5))
	if ts.IsZero() || input < 0 || output < 0 || cached < 0 || (input == 0 && output == 0 && cached == 0) {
		return TokenEntry{}, false
	}
	// Field 3 already includes thinking (9) and visible output (10).
	thinking := int64(hubNumber(usage, 9))
	if thinking < 0 || thinking > output {
		thinking = 0
	}

	model := hubModelID(usage)
	key := contentDedupKey("antigravity", ts, model, input, output, cached, thinking)
	if id := hubBytes(usage, 7); len(id) > 0 {
		key = fmt.Sprintf("antigravity:request:%s", id)
	}
	return TokenEntry{Source: "antigravity", Project: "antigravity", Model: model, Timestamp: ts, InputTokens: input, OutputTokens: output - thinking, ReasoningOutputTokens: thinking, CachedInputTokens: cached, DedupKey: key}, true
}

// Skip unrelated protobuf fields without decoding chat or tool content.
func hubField(data []byte, want protowire.Number, kind protowire.Type) []byte {
	for len(data) > 0 {
		num, typ, n := protowire.ConsumeTag(data)
		if n < 0 {
			return nil
		}
		data = data[n:]
		if num == want && typ == kind {
			return data
		}
		var ok bool
		data, ok = skipFieldValue(num, typ, data)
		if !ok {
			return nil
		}
	}
	return nil
}

func hubBytes(data []byte, num protowire.Number) []byte {
	v, _ := protowire.ConsumeBytes(hubField(data, num, protowire.BytesType))
	return v
}
func hubNumber(data []byte, num protowire.Number) uint64 {
	v, _ := protowire.ConsumeVarint(hubField(data, num, protowire.VarintType))
	return v
}
