package agents

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/golang/snappy"
	"github.com/syndtr/goleveldb/leveldb"
	"github.com/syndtr/goleveldb/leveldb/opt"
)

const (
	defaultClaudeAppIDBCompressedMaxBytes = int64(64 * 1024 * 1024)
	defaultClaudeAppIDBDecodedMaxBytes    = int64(256 * 1024 * 1024)
	defaultClaudeAppIDBCombinedMaxBytes   = int64(320 * 1024 * 1024)
	claudeAppIDBEnvelopeBytes             = 3
	claudeAppIDBDecodedLenPrefixBytes     = 10
)

func ParseClaudeAppWithOptions(opts scanOptions) (*ParseResult, error) {
	root, ok := claudeAppDataDir()
	if !ok {
		return &ParseResult{}, nil
	}
	ctx := contextForScan(opts)
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	if opts.FullReportStore != nil && opts.FullScan {
		return parseClaudeAppToFullReportStore(root, opts)
	}

	var entries []TokenEntry
	var events []SessionEvent

	// 1. Conversation list from Local Storage (chat sessions, no tokens yet)
	_, convEvents, err := parseClaudeAppConversationsWithContext(ctx, filepath.Join(root, "Local Storage", "leveldb"), nil)
	if err != nil {
		return nil, err
	}
	events = append(events, convEvents...)

	// 2. Per-message usage from IndexedDB blob shards. These are
	// claude-desktop entrypoint Claude Code sessions — only useful when
	// the user does not have the corresponding ~/.claude/projects/ JSONL
	// (e.g. cloud-only Claude Code sessions). Otherwise the entries are
	// dropped to avoid double-counting against the claude-code source.
	covered := claudeCodeKnownSessions()
	idbDir := filepath.Join(root, "IndexedDB", "https_claude.ai_0.indexeddb.blob")
	if e, ev, err := parseClaudeAppIDBBlobsWithContext(ctx, idbDir, covered, nil); err != nil {
		return nil, err
	} else if len(e) > 0 || len(ev) > 0 {
		entries = append(entries, e...)
		events = append(events, ev...)
	}

	// DedupKey-based dedup catches the case where multiple IDB blob shards
	// share the same requestId (Chromium snapshot rotation) or where the
	// IDB scan emits the same row twice across runs.
	entries = dedupeTokenEntriesByKey(entries)

	return &ParseResult{Entries: entries, Events: events}, nil
}

func parseClaudeAppToFullReportStore(root string, opts scanOptions) (*ParseResult, error) {
	store := opts.FullReportStore
	if store == nil {
		return nil, errors.New("full report store is unavailable")
	}
	ctx := contextForScan(opts)

	convSink, err := store.beginSyntheticResultWithContext(ctx, "claude-app", "@local-storage/react-query-cache-ls")
	if err != nil {
		return nil, err
	}
	if err := parseClaudeAppConversationsToSink(ctx, filepath.Join(root, "Local Storage", "leveldb"), convSink); err != nil {
		if abortErr := convSink.abort(); abortErr != nil {
			return nil, fmt.Errorf("%w; additionally failed to delete partial staged rows: %v", err, abortErr)
		}
		return nil, err
	}
	if err := convSink.finish(nil); err != nil {
		if abortErr := convSink.abort(); abortErr != nil {
			return nil, fmt.Errorf("%w; additionally failed to delete partial staged rows: %v", err, abortErr)
		}
		return nil, err
	}

	covered := claudeCodeKnownSessions()
	idbSink, err := store.beginSyntheticResultWithContext(ctx, "claude-app", "@indexeddb/https_claude.ai_0.indexeddb.blob")
	if err != nil {
		return nil, err
	}
	if err := parseClaudeAppIDBBlobsToSink(ctx, filepath.Join(root, "IndexedDB", "https_claude.ai_0.indexeddb.blob"), covered, idbSink); err != nil {
		if abortErr := idbSink.abort(); abortErr != nil {
			return nil, fmt.Errorf("%w; additionally failed to delete partial staged rows: %v", err, abortErr)
		}
		return nil, err
	}
	if err := idbSink.finish(nil); err != nil {
		if abortErr := idbSink.abort(); abortErr != nil {
			return nil, fmt.Errorf("%w; additionally failed to delete partial staged rows: %v", err, abortErr)
		}
		return nil, err
	}
	if err := store.finishSource("claude-app"); err != nil {
		return nil, err
	}
	return &ParseResult{fullReportStored: true, fullReportSource: "claude-app"}, nil
}

type claudeAppConv struct {
	UUID        string
	Model       string
	CreatedAt   string
	UpdatedAt   string
	ProjectUUID string
}

func claudeAppDataDir() (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	for _, dir := range claudeAppDataDirCandidates(home) {
		if fileExists(dir) {
			return dir, true
		}
	}
	return "", false
}

// claudeCodeKnownSessions returns the set of session UUIDs already captured by
// the local Claude Code parser (~/.claude/projects/*.jsonl).
func claudeCodeKnownSessions() map[string]bool {
	out := make(map[string]bool)
	home, err := os.UserHomeDir()
	if err != nil {
		return out
	}
	for _, root := range []string{filepath.Join(home, ".claude", "projects")} {
		filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			name := info.Name()
			if !strings.HasSuffix(name, ".jsonl") {
				return nil
			}
			out[strings.TrimSuffix(name, ".jsonl")] = true
			return nil
		})
	}
	return out
}

// --- Local Storage: chat conversation list ---------------------------------

func parseClaudeAppConversationsToSink(ctx context.Context, ldbDir string, sink fullReportFileSink) error {
	_, _, err := parseClaudeAppConversationsWithContext(ctx, ldbDir, sink)
	return err
}

func parseClaudeAppConversationsWithContext(ctx context.Context, ldbDir string, sink fullReportFileSink) ([]claudeAppConv, []SessionEvent, error) {
	if err := checkContext(ctx); err != nil {
		return nil, nil, err
	}
	if !fileExists(ldbDir) {
		return nil, nil, nil
	}

	raw, err := readChromiumLocalStorageValue(ldbDir, "https://claude.ai", "react-query-cache-ls")
	if err != nil || len(raw) == 0 {
		return nil, nil, nil
	}

	var cache struct {
		ClientState struct {
			Queries []struct {
				QueryKey []json.RawMessage `json:"queryKey"`
				State    struct {
					Data json.RawMessage `json:"data"`
				} `json:"state"`
			} `json:"queries"`
		} `json:"clientState"`
	}
	if json.Unmarshal(raw, &cache) != nil {
		return nil, nil, nil
	}

	type conversation struct {
		UUID        string `json:"uuid"`
		Name        string `json:"name"`
		Model       string `json:"model"`
		CreatedAt   string `json:"created_at"`
		UpdatedAt   string `json:"updated_at"`
		ProjectUUID string `json:"project_uuid"`
	}

	seen := make(map[string]bool)
	var convs []claudeAppConv
	var events []SessionEvent
	for _, q := range cache.ClientState.Queries {
		if err := checkContext(ctx); err != nil {
			return nil, nil, err
		}
		if len(q.QueryKey) == 0 {
			continue
		}
		var head string
		if json.Unmarshal(q.QueryKey[0], &head) != nil || head != "chat_conversation_list" {
			continue
		}
		var page struct {
			Data []conversation `json:"data"`
		}
		if json.Unmarshal(q.State.Data, &page) != nil {
			continue
		}
		for _, c := range page.Data {
			if err := checkContext(ctx); err != nil {
				return nil, nil, err
			}
			if c.UUID == "" || seen[c.UUID] {
				continue
			}
			seen[c.UUID] = true

			start, err := time.Parse(time.RFC3339Nano, c.CreatedAt)
			if err != nil {
				continue
			}
			end, err := time.Parse(time.RFC3339Nano, c.UpdatedAt)
			if err != nil {
				end = start
			}
			project := c.ProjectUUID
			if project == "" {
				project = "claude-app"
			}
			convs = append(convs, claudeAppConv{
				UUID: c.UUID, Model: c.Model, CreatedAt: c.CreatedAt,
				UpdatedAt: c.UpdatedAt, ProjectUUID: project,
			})
			startEvent := SessionEvent{SessionID: c.UUID, Source: "claude-app", Project: project, Timestamp: start, Role: "user", Synthetic: true}
			endEvent := SessionEvent{SessionID: c.UUID, Source: "claude-app", Project: project, Timestamp: end, Role: "assistant"}
			if err := emitClaudeAppEvent(sink, &events, startEvent); err != nil {
				return nil, nil, err
			}
			if err := emitClaudeAppEvent(sink, &events, endEvent); err != nil {
				return nil, nil, err
			}
		}
	}
	return convs, events, nil
}

// readChromiumLocalStorageValue opens a (snapshotted copy of) the Chromium
// Local Storage LevelDB and returns the decoded value for the given origin +
// key. Chromium prefixes each value byte with 0x00 (UTF-16-LE) or 0x01
// (Latin-1).
func readChromiumLocalStorageValue(srcDir, origin, key string) ([]byte, error) {
	dir, err := snapshotLevelDB(srcDir)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	db, err := leveldb.OpenFile(dir, &opt.Options{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer db.Close()

	// Chromium Local Storage keys: "_<origin>" + 0x00 + 0x01 + <key>
	composed := append([]byte("_"+origin), 0x00, 0x01)
	composed = append(composed, []byte(key)...)
	val, err := db.Get(composed, nil)
	if err != nil {
		return nil, err
	}
	if len(val) == 0 {
		return nil, errors.New("empty value")
	}
	switch val[0] {
	case 0x00: // UTF-16-LE
		body := val[1:]
		if len(body)%2 != 0 {
			body = body[:len(body)-1]
		}
		u := make([]uint16, len(body)/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(body[i*2:])
		}
		return []byte(string(utf16.Decode(u))), nil
	case 0x01: // Latin-1
		return val[1:], nil
	default:
		return val, nil
	}
}

// snapshotLevelDB copies a Chromium-managed LevelDB to a fresh tempdir so we
// can open it read-only without fighting the live LOCK.
func snapshotLevelDB(src string) (string, error) {
	dst, err := os.MkdirTemp("", "decade-leveldb-")
	if err != nil {
		return "", err
	}
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(dst)
		}
	}()

	entries, err := os.ReadDir(src)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if name == "LOCK" {
			continue
		}
		if err := copyFile(filepath.Join(src, name), filepath.Join(dst, name)); err != nil {
			return "", err
		}
	}
	cleanup = false
	return dst, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// --- IndexedDB: per-message usage from snappy-compressed V8 blobs ----------

type claudeAppUsageRecord struct {
	requestID  string
	sessionID  string
	cwd        string
	model      string
	timestamp  time.Time
	role       string
	input      int64
	output     int64
	cacheRead  int64
	cacheWrite int64
}

func parseClaudeAppIDBBlobsToSink(ctx context.Context, blobRoot string, covered map[string]bool, sink fullReportFileSink) error {
	_, _, err := parseClaudeAppIDBBlobsWithContext(ctx, blobRoot, covered, sink)
	return err
}

func parseClaudeAppIDBBlobsWithContext(ctx context.Context, blobRoot string, covered map[string]bool, sink fullReportFileSink) ([]TokenEntry, []SessionEvent, error) {
	if err := checkContext(ctx); err != nil {
		return nil, nil, err
	}
	if !fileExists(blobRoot) {
		return nil, nil, nil
	}

	var entries []TokenEntry
	var events []SessionEvent
	seenReq := make(map[string]bool)
	seenSession := make(map[string]bool)

	err := filepath.Walk(blobRoot, func(path string, info os.FileInfo, err error) error {
		if err := checkContext(ctx); err != nil {
			return err
		}
		if err != nil || info.IsDir() {
			return nil
		}
		decoded, ok, err := readClaudeAppIDBDecodedBlob(ctx, path, info)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		return scanClaudeAppUsageWithContext(ctx, decoded, func(r claudeAppUsageRecord) error {
			if r.requestID == "" || seenReq[r.requestID] {
				return nil
			}
			seenReq[r.requestID] = true

			if r.sessionID != "" && covered[r.sessionID] {
				// The local Claude Code parser already covers this session.
				return nil
			}

			project := "claude-app"
			if r.cwd != "" {
				project = filepath.Base(r.cwd)
			}
			model := r.model
			if model == "" {
				model = "unknown"
			}

			// cache_creation_input_tokens (r.cacheWrite) is billed at ~1.25×
			// input price by Anthropic; we don't have a separate field for
			// it, so fold it into InputTokens (priced at 1.0×) which is
			// closer to truth than dropping it on the floor.
			//
			// DedupKey carries the upstream requestId so multiple scans of
			// the IDB blob (or merging with claude-code jsonl, which uses a
			// different namespace prefix) never double-count the same
			// request.
			entry := TokenEntry{
				Source:            "claude-app",
				Model:             model,
				Project:           project,
				Timestamp:         r.timestamp,
				InputTokens:       r.input + r.cacheWrite,
				OutputTokens:      r.output,
				CachedInputTokens: r.cacheRead,
				DedupKey:          "claude-app:req:" + r.requestID,
			}
			if err := emitClaudeAppEntry(sink, &entries, entry); err != nil {
				return err
			}

			if r.sessionID != "" && !seenSession[r.sessionID+"|"+r.timestamp.String()] {
				seenSession[r.sessionID+"|"+r.timestamp.String()] = true
				event := SessionEvent{
					SessionID: r.sessionID,
					Source:    "claude-app",
					Project:   project,
					Timestamp: r.timestamp,
					Role:      r.role,
				}
				if err := emitClaudeAppEvent(sink, &events, event); err != nil {
					return err
				}
			}
			return nil
		})
	})
	if err != nil {
		return nil, nil, err
	}

	return entries, events, nil
}

func readClaudeAppIDBDecodedBlob(ctx context.Context, path string, info os.FileInfo) ([]byte, bool, error) {
	if err := checkContext(ctx); err != nil {
		return nil, false, err
	}
	if info == nil {
		stat, err := os.Stat(path)
		if err != nil {
			return nil, false, nil
		}
		info = stat
	}
	fileSize := info.Size()
	if fileSize <= claudeAppIDBEnvelopeBytes {
		return nil, false, nil
	}

	compressedMax, decodedMax, combinedMax := claudeAppIDBBlobLimits()
	compressedSize := fileSize - claudeAppIDBEnvelopeBytes
	if compressedSize > compressedMax {
		return nil, false, nil
	}

	prefix, err := readFilePrefix(path, minInt64(fileSize, claudeAppIDBEnvelopeBytes+claudeAppIDBDecodedLenPrefixBytes))
	if err != nil || int64(len(prefix)) <= claudeAppIDBEnvelopeBytes {
		return nil, false, nil
	}
	decodedLen, err := snappy.DecodedLen(prefix[claudeAppIDBEnvelopeBytes:])
	if err != nil {
		return nil, false, nil
	}
	if !claudeAppIDBDecodedLenAllowed(int64(decodedLen), compressedSize, decodedMax, combinedMax) {
		return nil, false, nil
	}
	if err := checkContext(ctx); err != nil {
		return nil, false, err
	}

	raw, err := os.ReadFile(path)
	if err != nil || int64(len(raw)) <= claudeAppIDBEnvelopeBytes {
		return nil, false, nil
	}
	compressedSize = int64(len(raw)) - claudeAppIDBEnvelopeBytes
	if compressedSize > compressedMax {
		return nil, false, nil
	}
	decodedLen, err = snappy.DecodedLen(raw[claudeAppIDBEnvelopeBytes:])
	if err != nil {
		return nil, false, nil
	}
	if !claudeAppIDBDecodedLenAllowed(int64(decodedLen), compressedSize, decodedMax, combinedMax) {
		return nil, false, nil
	}
	if err := checkContext(ctx); err != nil {
		return nil, false, err
	}

	decoded, err := snappy.Decode(make([]byte, 0, decodedLen), raw[claudeAppIDBEnvelopeBytes:])
	if err != nil {
		return nil, false, nil
	}
	return decoded, true, nil
}

func claudeAppIDBBlobLimits() (int64, int64, int64) {
	return fullReportIntEnv("DECADE_COLLECTOR_CLAUDE_APP_IDB_COMPRESSED_MAX_BYTES", defaultClaudeAppIDBCompressedMaxBytes, 1, 1<<50),
		fullReportIntEnv("DECADE_COLLECTOR_CLAUDE_APP_IDB_DECODED_MAX_BYTES", defaultClaudeAppIDBDecodedMaxBytes, 1, 1<<50),
		fullReportIntEnv("DECADE_COLLECTOR_CLAUDE_APP_IDB_COMBINED_MAX_BYTES", defaultClaudeAppIDBCombinedMaxBytes, 1, 1<<50)
}

func claudeAppIDBDecodedLenAllowed(decodedLen, compressedSize, decodedMax, combinedMax int64) bool {
	if decodedLen < 0 || compressedSize < 0 || decodedLen > decodedMax {
		return false
	}
	if compressedSize > combinedMax {
		return false
	}
	return decodedLen <= combinedMax-compressedSize
}

func readFilePrefix(path string, n int64) ([]byte, error) {
	if n <= 0 {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	buf := make([]byte, int(n))
	read, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return buf[:read], nil
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func emitClaudeAppEntry(sink fullReportFileSink, entries *[]TokenEntry, entry TokenEntry) error {
	if sink != nil {
		return sink.AddEntry(entry)
	}
	*entries = append(*entries, entry)
	return nil
}

func emitClaudeAppEvent(sink fullReportFileSink, events *[]SessionEvent, event SessionEvent) error {
	if sink != nil {
		return sink.AddEvent(event)
	}
	*events = append(*events, event)
	return nil
}

type claudeAppUsageRecordCallback func(claudeAppUsageRecord) error

func scanClaudeAppUsageWithContext(ctx context.Context, buf []byte, emit claudeAppUsageRecordCallback) error {
	if emit == nil {
		return nil
	}
	needle := []byte("\x22\x05usage\x6f")

	for i := 0; i+len(needle) < len(buf); {
		if err := checkContext(ctx); err != nil {
			return err
		}
		j, err := indexOfWithContext(ctx, buf, needle, i)
		if err != nil {
			return err
		}
		if j < 0 {
			break
		}
		i = j + 1
		obj, _ := v8ParseSimpleObject(buf, j+7)
		if obj == nil {
			continue
		}
		input, _ := obj["input_tokens"].(int64)
		output, _ := obj["output_tokens"].(int64)
		cacheRead, _ := obj["cache_read_input_tokens"].(int64)
		cacheWrite, _ := obj["cache_creation_input_tokens"].(int64)
		if input == 0 && output == 0 && cacheRead == 0 && cacheWrite == 0 {
			continue
		}

		rec := claudeAppUsageRecord{
			input: input, output: output, cacheRead: cacheRead, cacheWrite: cacheWrite,
		}

		// Stable assistant-message envelope keys live within ~3KB of the
		// usage block — small enough to scan without ambiguity.
		const window = 3000
		lo := j - window
		if lo < 0 {
			lo = 0
		}
		hi := j + window
		if hi > len(buf) {
			hi = len(buf)
		}
		region := buf[lo:hi]
		base := lo

		rec.requestID = nearbyString(buf, region, base, j, "requestId")
		rec.sessionID = nearbyString(buf, region, base, j, "sessionId")
		rec.cwd = nearbyString(buf, region, base, j, "cwd")
		rec.model = nearbyString(buf, region, base, j, "model")
		rec.role = nearbyString(buf, region, base, j, "type")
		if ts := nearbyString(buf, region, base, j, "timestamp"); ts != "" {
			if t, err := time.Parse(time.RFC3339Nano, ts); err == nil {
				rec.timestamp = t
			} else if t, err := time.Parse("2006-01-02T15:04:05.000Z", ts); err == nil {
				rec.timestamp = t
			}
		}

		if rec.timestamp.IsZero() {
			continue
		}
		if err := emit(rec); err != nil {
			return err
		}
	}
	return checkContext(ctx)
}

// nearbyString looks for a OneByteString key with the given name inside
// `region` (a window of `buf`), then reads the immediately following string
// value. Falls back to nil if not found.
func nearbyString(buf, region []byte, base, center int, name string) string {
	pat := append([]byte{0x22, byte(len(name))}, name...)
	idx := lastIndexBefore(region, pat, center-base)
	if idx < 0 {
		idx = indexOf(region, pat, center-base)
		if idx < 0 {
			return ""
		}
	}
	pos := base + idx + len(pat)
	if pos >= len(buf) {
		return ""
	}
	s, _ := v8ReadString(buf, pos)
	return s
}

func lastIndexBefore(haystack, needle []byte, before int) int {
	if before > len(haystack) {
		before = len(haystack)
	}
	last := -1
	for i := 0; i+len(needle) <= before; i++ {
		if equalAt(haystack, needle, i) {
			last = i
		}
	}
	return last
}

func indexOf(haystack, needle []byte, from int) int {
	for i := from; i+len(needle) <= len(haystack); i++ {
		if equalAt(haystack, needle, i) {
			return i
		}
	}
	return -1
}

func indexOfWithContext(ctx context.Context, haystack, needle []byte, from int) (int, error) {
	for i := from; i+len(needle) <= len(haystack); i++ {
		if i&0x3fff == 0 {
			if err := checkContext(ctx); err != nil {
				return -1, err
			}
		}
		if equalAt(haystack, needle, i) {
			return i, nil
		}
	}
	return -1, nil
}

func equalAt(haystack, needle []byte, at int) bool {
	for k := 0; k < len(needle); k++ {
		if haystack[at+k] != needle[k] {
			return false
		}
	}
	return true
}

// --- minimal V8 ValueSerializer reader ------------------------------------

func v8Varint(buf []byte, i int) (uint64, int, bool) {
	var res uint64
	var shift uint
	for {
		if i >= len(buf) {
			return 0, i, false
		}
		b := buf[i]
		i++
		res |= uint64(b&0x7F) << shift
		if b&0x80 == 0 {
			return res, i, true
		}
		shift += 7
		if shift > 63 {
			return 0, i, false
		}
	}
}

func v8Zigzag(v uint64) int64 {
	return int64(v>>1) ^ -int64(v&1)
}

func v8ReadString(buf []byte, i int) (string, int) {
	if i >= len(buf) {
		return "", i
	}
	tag := buf[i]
	switch tag {
	case 0x22: // OneByteString (Latin-1)
		n, j, ok := v8Varint(buf, i+1)
		// n is a uint64. A corrupt or tampered LevelDB can set its high bit,
		// which makes int(n) negative, slips past a `j+int(n) > len(buf)`
		// check, and then panics on a slice with low > high, taking the whole
		// scan down. Comparing in uint64 space cannot overflow.
		if !ok || n > uint64(len(buf)-j) {
			return "", i
		}
		return string(buf[j : j+int(n)]), j + int(n)
	case 0x53: // Utf8String
		n, j, ok := v8Varint(buf, i+1)
		if !ok || n > uint64(len(buf)-j) {
			return "", i
		}
		return string(buf[j : j+int(n)]), j + int(n)
	case 0x63: // TwoByteString (UTF-16-LE, length in bytes)
		n, j, ok := v8Varint(buf, i+1)
		if !ok || n > uint64(len(buf)-j) || n%2 != 0 {
			return "", i
		}
		u := make([]uint16, n/2)
		for k := range u {
			u[k] = binary.LittleEndian.Uint16(buf[j+k*2:])
		}
		return string(utf16.Decode(u)), j + int(n)
	}
	return "", i
}

func v8SkipValue(buf []byte, i int) (int, bool) {
	if i >= len(buf) {
		return i, false
	}
	t := buf[i]
	switch t {
	case 0x30, 0x5F, 0x54, 0x46: // null, undefined, true, false
		return i + 1, true
	case 0x49: // Int32 zigzag
		_, j, ok := v8Varint(buf, i+1)
		return j, ok
	case 0x55: // Uint32
		_, j, ok := v8Varint(buf, i+1)
		return j, ok
	case 0x4E: // Double
		if i+9 > len(buf) {
			return i, false
		}
		return i + 9, true
	case 0x22, 0x53, 0x63: // strings
		_, j := v8ReadString(buf, i)
		if j == i {
			return i, false
		}
		return j, true
	case 0x6F: // BeginJSObject
		j := i + 1
		for j < len(buf) {
			if buf[j] == 0x7B {
				j++
				_, j, ok := v8Varint(buf, j)
				if !ok {
					return j, false
				}
				return j, true
			}
			var ok bool
			j, ok = v8SkipValue(buf, j)
			if !ok {
				return j, false
			}
			j, ok = v8SkipValue(buf, j)
			if !ok {
				return j, false
			}
		}
		return j, false
	case 0x61: // BeginSparseJSArray
		_, j, ok := v8Varint(buf, i+1)
		if !ok {
			return j, false
		}
		for j < len(buf) {
			if buf[j] == 0x40 {
				j++
				_, j, ok = v8Varint(buf, j)
				if !ok {
					return j, false
				}
				_, j, ok = v8Varint(buf, j)
				return j, ok
			}
			j, ok = v8SkipValue(buf, j)
			if !ok {
				return j, false
			}
			j, ok = v8SkipValue(buf, j)
			if !ok {
				return j, false
			}
		}
		return j, false
	case 0x41: // BeginDenseJSArray
		_, j, ok := v8Varint(buf, i+1)
		if !ok {
			return j, false
		}
		for j < len(buf) {
			if buf[j] == 0x24 {
				j++
				_, j, ok = v8Varint(buf, j)
				if !ok {
					return j, false
				}
				_, j, ok = v8Varint(buf, j)
				return j, ok
			}
			j, ok = v8SkipValue(buf, j)
			if !ok {
				return j, false
			}
		}
		return j, false
	}
	return i, false
}

// v8ParseSimpleObject parses a JS object whose values are scalars, nested
// objects, or arrays. Arrays and unsupported nested values are skipped while
// keeping the parent in sync.
func v8ParseSimpleObject(buf []byte, i int) (map[string]interface{}, int) {
	if i >= len(buf) || buf[i] != 0x6F {
		return nil, i
	}
	i++
	obj := map[string]interface{}{}
	for {
		if i >= len(buf) {
			return nil, i
		}
		if buf[i] == 0x7B {
			i++
			_, j, ok := v8Varint(buf, i)
			if !ok {
				return nil, j
			}
			return obj, j
		}
		key, j := v8ReadString(buf, i)
		if j == i {
			return nil, i
		}
		i = j
		if i >= len(buf) {
			return nil, i
		}
		t := buf[i]
		switch t {
		case 0x49:
			n, j, ok := v8Varint(buf, i+1)
			if !ok {
				return nil, j
			}
			obj[key] = v8Zigzag(n)
			i = j
		case 0x55:
			n, j, ok := v8Varint(buf, i+1)
			if !ok {
				return nil, j
			}
			obj[key] = int64(n)
			i = j
		case 0x4E:
			if i+9 > len(buf) {
				return nil, i
			}
			bits := binary.LittleEndian.Uint64(buf[i+1 : i+9])
			obj[key] = math.Float64frombits(bits)
			i += 9
		case 0x22, 0x53, 0x63:
			s, j := v8ReadString(buf, i)
			obj[key] = s
			i = j
		case 0x30, 0x5F:
			obj[key] = nil
			i++
		case 0x54:
			obj[key] = true
			i++
		case 0x46:
			obj[key] = false
			i++
		case 0x6F:
			nested, j := v8ParseSimpleObject(buf, i)
			if nested == nil {
				j2, ok := v8SkipValue(buf, i)
				if !ok {
					return nil, i
				}
				i = j2
			} else {
				obj[key] = nested
				i = j
			}
		case 0x61, 0x41:
			j, ok := v8SkipValue(buf, i)
			if !ok {
				return nil, i
			}
			i = j
		default:
			return nil, i
		}
	}
}
