package agents

import (
	"cmp"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

// Hub and IDE both store local SQLite conversation DBs under ~/.gemini/<dir>/conversations.
// Deduplicate across databases per source, not just within each conversation.
func parseAntigravityHub() ([]*ParseResult, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	type localSource struct {
		source string
		subDir string
	}
	targets := []localSource{
		{source: "antigravity", subDir: "antigravity"},
		{source: "antigravity-ide", subDir: "antigravity-ide"},
	}

	var results []*ParseResult
	for _, target := range targets {
		res, err := parseAntigravityLocalConversations(filepath.Join(home, ".gemini", target.subDir, "conversations"), target.source)
		if err != nil {
			logf("  %s: read conversations dir: %v", target.source, err)
			continue
		}
		if res != nil {
			results = append(results, res)
		}
	}
	return results, nil
}

func parseAntigravityLocalConversations(dir, source string) (*ParseResult, error) {
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names := make(hubModelNames)
	var entries []TokenEntry
	var rawEvents []SessionEvent
	for _, f := range files {
		if !f.Type().IsRegular() || filepath.Ext(f.Name()) != ".db" {
			continue
		}
		conv, err := readHubConversationWithSource(filepath.Join(dir, f.Name()), source, names)
		if err != nil {
			logf("  %s: read conversation: %v", source, err)
			continue
		}
		entries = append(entries, conv.entries...)
		rawEvents = append(rawEvents, conv.events...)
	}
	if len(entries)+len(rawEvents) == 0 {
		return nil, nil
	}
	// A request copied to a fork may have a local fallback in only one
	// database. Resolve those hints before choosing the surviving copy.
	hints := make(hubModelNames)
	for _, e := range entries {
		key := hubModelKey{e.ModelID, e.DedupKey}
		if _, exact := names[key]; !exact && e.Model != "" {
			hints.add(key, e.Model)
		}
	}
	for i := range entries {
		e := &entries[i]
		// Request metadata can live in the original DB while the step is
		// replayed in a fork. Then prefer a local, unambiguous enum name.
		key := hubModelKey{e.ModelID, e.DedupKey}
		request, found := names[key]
		if found {
			e.Model = cmp.Or(request, e.ModelID)
		} else {
			e.Model = cmp.Or(hints[key], names[hubModelKey{model: e.ModelID}], e.ModelID)
		}
		// Hub display names sharing one enum must remain distinct buckets.
		e.ModelID = ""
	}
	// A branch replays the original message IDs. Give the original conversation
	// priority even when its file sorts after a fork. A pure copy adds no session.
	events := dedupeAntigravityEvents(rawEvents)
	return &ParseResult{Entries: dedupeTokenEntriesByKey(entries), Events: events}, nil
}

// dedupeAntigravityEvents collapses fork-copied events across conversation DBs,
// giving original conversations priority over branched copies regardless of
// file sort order.
func dedupeAntigravityEvents(events []SessionEvent) []SessionEvent {
	if len(events) == 0 {
		return events
	}
	var originals, branches []SessionEvent
	for _, e := range events {
		if e.Branch {
			branches = append(branches, e)
		} else {
			originals = append(originals, e)
		}
	}
	seen := make(map[string]bool, len(events))
	out := make([]SessionEvent, 0, len(events))
	for _, group := range [][]SessionEvent{originals, branches} {
		for _, e := range group {
			if e.EventID != "" {
				if seen[e.EventID] {
					continue
				}
				seen[e.EventID] = true
			}
			out = append(out, e)
		}
	}
	return out
}

type hubConversation struct {
	entries []TokenEntry
	events  []SessionEvent
	branch  bool
}

type hubModelKey struct {
	model   string
	request string
}

// Empty values mark conflicting names permanently, independent of row order.
type hubModelNames map[hubModelKey]string

func (names hubModelNames) add(key hubModelKey, name string) {
	if old, ok := names[key]; ok && old != name {
		name = ""
	}
	names[key] = name
}

func openAntigravityConversation(path string) (*sql.DB, error) {
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}
	return sql.Open(sqliteDriver, uri.String())
}

func readHubConversationWithSource(path, source string, names hubModelNames) (*hubConversation, error) {
	db, err := openAntigravityConversation(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	return readAntigravitySteps(db, source, source+":"+filepath.Base(path), names)
}

// Hub, IDE and current agy databases share the same step metadata format.
// Leave session empty for token-only scans.
func readAntigravitySteps(db *sql.DB, source, session string, names hubModelNames) (*hubConversation, error) {
	conv := &hubConversation{}
	// Older databases can lack parent_references or step_type.
	var rows *sql.Rows
	var err error
	if session != "" {
		_ = db.QueryRow("SELECT EXISTS(SELECT 1 FROM parent_references)").Scan(&conv.branch)
		rows, err = db.Query("SELECT step_type, metadata FROM steps WHERE metadata IS NOT NULL")
	}
	if session == "" || err != nil {
		rows, err = db.Query("SELECT 0, metadata FROM steps WHERE metadata IS NOT NULL")
		if err != nil {
			return nil, err
		}
	}
	defer func() { _ = rows.Close() }()
	local := make(hubModelNames)
	for rows.Next() {
		var data sql.RawBytes
		var kind int
		if err := rows.Scan(&kind, &data); err != nil {
			return nil, err
		}
		entry, ok := parseHubStepWithSource(data, source)
		// User input (14) and planner response (15) are conversational
		// messages. Tool steps and internal summaries are not messages.
		if session != "" && (kind == 14 || kind == 15 || (kind == 0 && ok)) {
			if ts := hubTime(data); !ts.IsZero() {
				role := "assistant"
				if kind == 14 {
					role = "user"
				}
				id := antigravityStepEventID(kind, string(hubBytes(data, 12)), entry, ok, ts)
				conv.events = append(conv.events, SessionEvent{
					Source:    source,
					Project:   source,
					SessionID: session,
					EventID:   id,
					Timestamp: ts,
					Role:      role,
					Branch:    conv.branch,
				})
			}
		}
		if !ok {
			continue
		}
		entry.ModelID = entry.Model
		if names != nil {
			entry.Model = ""
		}
		conv.entries = append(conv.entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(conv.entries) == 0 {
		return conv, nil
	}

	// Only use generator metadata to resolve display names. Some steps have
	// no generator row, and the two tables describe overlapping usage.
	models, err := db.Query("SELECT data FROM gen_metadata")
	if err != nil {
		return conv, nil
	}
	defer func() { _ = models.Close() }()
	for models.Next() {
		var data sql.RawBytes
		if err := models.Scan(&data); err != nil {
			return nil, err
		}
		chat := hubBytes(data, 1)
		usage := hubBytes(chat, 4)
		name := strings.TrimSpace(string(hubBytes(chat, 21)))
		if len(usage) == 0 || name == "" {
			continue
		}
		id := hubModelID(usage)
		key := hubModelKey{model: id}
		if names == nil {
			// The CLI still groups by enum and uses a single display name.
			if local[key] == "" {
				local[key] = name
			}
			continue
		}
		local.add(key, name)
		names.add(key, name)
		if req := hubBytes(usage, 7); len(req) > 0 {
			names.add(hubModelKey{id, hubRequestKey(source, req)}, name)
		}
	}
	for i := range conv.entries {
		e := &conv.entries[i]
		e.Model = cmp.Or(local[hubModelKey{model: e.ModelID}], e.Model)
	}
	return conv, models.Err()
}

func hubRequestKey(source string, id []byte) string {
	return fmt.Sprintf("%s:request:%s", source, id)
}

// antigravityStepEventID returns a fork-stable EventID that does not collapse
// a turn's user prompt (step_type 14) with its planner replies (step_type 15).
// In AntiGravity DBs, field 12 is a turn UUID shared across both step types.
func antigravityStepEventID(kind int, turnID string, entry TokenEntry, hasUsage bool, ts time.Time) string {
	if kind == 14 {
		if turnID != "" {
			return turnID + ":user"
		}
		return ""
	}
	if hasUsage && entry.DedupKey != "" {
		return entry.DedupKey
	}
	if turnID != "" {
		return fmt.Sprintf("%s:assistant:%d", turnID, ts.UnixNano())
	}
	return ""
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
	return parseHubStepWithSource(data, "antigravity")
}

func parseHubStepWithSource(data []byte, source string) (TokenEntry, bool) {
	usage := hubBytes(data, 9)
	if len(usage) == 0 {
		return TokenEntry{}, false
	}
	ts := hubTime(data)
	input := int64(hubNumber(usage, 2))
	output := int64(hubNumber(usage, 3))
	cached := int64(hubNumber(usage, 5))
	cacheCreate := int64(hubNumber(usage, 6))
	if ts.IsZero() || input < 0 || output < 0 || cached < 0 || cacheCreate < 0 || (input == 0 && output == 0 && cached == 0 && cacheCreate == 0) {
		return TokenEntry{}, false
	}
	// Field 3 already includes thinking (9) and visible output (10).
	thinking := int64(hubNumber(usage, 9))
	if thinking < 0 || thinking > output {
		thinking = 0
	}

	model := hubModelID(usage)
	key := contentDedupKey(source, ts, model, input, output, cached, thinking, formatInt(cacheCreate))
	if id := hubBytes(usage, 7); len(id) > 0 {
		key = hubRequestKey(source, id)
	}
	return TokenEntry{
		Source:                   source,
		Project:                  source,
		Model:                    model,
		Timestamp:                ts,
		InputTokens:              input,
		OutputTokens:             output - thinking,
		ReasoningOutputTokens:    thinking,
		CachedInputTokens:        cached,
		CacheCreationInputTokens: cacheCreate,
		DedupKey:                 key,
	}, true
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
