package agents

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

// Current Grok Build / Cursor agent-host sessions live under
// <dir>/agent-host-daemon/sessions/<session-id>/session.sqlite. Conversation
// messages are JSON blobs keyed by 32-byte hashes; per-inference token counts
// are recorded in daemon.log next to the matching RunInference invocation.

type grokBuildAgentHostMeta struct {
	SessionID      string   `json:"sessionId"`
	CreatedAtMs    int64    `json:"createdAtMs"`
	UpdatedAtMs    int64    `json:"updatedAtMs"`
	WorkspacePaths []string `json:"workspacePaths"`
}

type grokBuildAgentHostManifest struct {
	SessionID           string `json:"sessionId"`
	CreatedAtMs         int64  `json:"createdAtMs"`
	LatestRootBlobIDHex string `json:"latestRootBlobIdHex"`
	ListHeads           struct {
		Turns   int `json:"turns"`
		Prompt  int `json:"prompt"`
		Archive int `json:"archives"`
	} `json:"listHeads"`
}

type grokBuildAgentHostRoot struct {
	LastTurn string `json:"lastTurn"`
}

type grokBuildAgentHostMessage struct {
	Role            string          `json:"role"`
	ID              string          `json:"id"`
	Content         json.RawMessage `json:"content"`
	ProviderOptions struct {
		Cursor struct {
			IsSummary              bool   `json:"isSummary"`
			ModelProviderMessageID string `json:"modelProviderMessageId"`
		} `json:"cursor"`
	} `json:"providerOptions"`
}

type grokBuildAgentHostTurn struct {
	UUID      string
	Start     time.Time
	End       time.Time
	MessageID []string
}

type grokBuildAgentHostSession struct {
	ID      string
	Project string
	Model   string
	Start   time.Time
	End     time.Time
	Turns   map[string]grokBuildAgentHostTurn
}

var (
	grokBuildTimestampTagRE = regexp.MustCompile(`<timestamp>(.*?)</timestamp>`)
	grokBuildDisplayTimeRE  = regexp.MustCompile(`^(.+?) \((UTC)(?:([+-]\d{1,2})(?::(\d{2}))?)?\)$`)
	grokBuildInferenceRE    = regexp.MustCompile(`RunInference invocation=([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})`)
	grokBuildTokenDetailRE  = regexp.MustCompile(`^(\S+) DEBUG Setting token details for client token ring meta=\{.*?modelName: "([^"]*)".*?inputTokens: (-?\d+), outputTokens: (-?\d+), cacheReadTokens: (-?\d+), cacheWriteTokens: (-?\d+)`)
)

func grokBuildAgentHostFiles(dir string) []scanFile {
	var files []scanFile
	seen := map[string]bool{}
	for _, root := range grokBuildAgentHostRoots(dir) {
		if seen[root] {
			continue
		}
		seen[root] = true
		files = append(files, grokBuildAgentHostSessionFiles(root)...)
		if logPath := filepath.Join(root, "daemon.log"); fileExists(logPath) {
			rp := root
			lp := logPath
			files = append(files, scanFile{
				Path: lp,
				Parse: func() (*ParseResult, error) {
					return parseGrokBuildAgentHostLog(rp, lp, nil)
				},
				ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
					_, err := parseGrokBuildAgentHostLog(rp, lp, sink)
					return nil, err
				},
			})
		}
	}
	return files
}

func grokBuildAgentHostRoots(dir string) []string {
	var roots []string
	if grokBuildLooksLikeAgentHost(dir) {
		roots = append(roots, dir)
	}
	nested := filepath.Join(dir, "agent-host-daemon")
	if nested != dir && grokBuildLooksLikeAgentHost(nested) {
		roots = append(roots, nested)
	}
	return roots
}

func grokBuildLooksLikeAgentHost(dir string) bool {
	sessionsDir := filepath.Join(dir, "sessions")
	entries, err := os.ReadDir(sessionsDir)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() && fileExists(filepath.Join(sessionsDir, entry.Name(), "session.sqlite")) {
				return true
			}
		}
	}
	return fileExists(filepath.Join(dir, "data.sqlite")) || fileExists(filepath.Join(dir, "daemon.log"))
}

func grokBuildAgentHostSessionFiles(root string) []scanFile {
	sessionsDir := filepath.Join(root, "sessions")
	entries, err := os.ReadDir(sessionsDir)
	if err != nil {
		return nil
	}
	var files []scanFile
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		sessionDir := filepath.Join(sessionsDir, entry.Name())
		dbPath := filepath.Join(sessionDir, "session.sqlite")
		if !fileExists(dbPath) {
			continue
		}
		sd := sessionDir
		rd := root
		sid := entry.Name()
		files = append(files, scanFile{
			Path: dbPath,
			CanReuse: func(json.RawMessage) bool {
				return standaloneSQLite(dbPath)
			},
			Parse: func() (*ParseResult, error) {
				return parseGrokBuildAgentHostSession(sd, rd, sid, nil)
			},
			ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
				_, err := parseGrokBuildAgentHostSession(sd, rd, sid, sink)
				return nil, err
			},
		})
	}
	return files
}

func parseGrokBuildAgentHostSession(sessionDir, daemonRoot, sessionID string, sink fullReportFileSink) (*ParseResult, error) {
	info, err := loadGrokBuildAgentHostSession(sessionDir, daemonRoot, sessionID)
	if err != nil || info == nil {
		return &ParseResult{}, nil
	}

	db, err := openGrokBuildSQLite(filepath.Join(sessionDir, "session.sqlite"))
	if err != nil {
		return &ParseResult{}, nil
	}
	defer db.Close()

	blobs, err := readGrokBuildAgentHostBlobs(db)
	if err != nil {
		return &ParseResult{}, nil
	}
	manifest, _ := readGrokBuildAgentHostManifest(db)
	promptCount := manifest.ListHeads.Prompt
	if promptCount <= 0 {
		promptCount = grokBuildAgentHostListCount(db, "agentHost:prompt:")
	}

	messageTurn := map[string]grokBuildAgentHostTurn{}
	for _, turn := range info.Turns {
		for _, id := range turn.MessageID {
			messageTurn[id] = turn
		}
	}

	var events []SessionEvent
	var sinkErr error
	emitEvent := func(event SessionEvent) {
		if sinkErr != nil {
			return
		}
		if sink != nil {
			sinkErr = sink.AddEvent(event)
			return
		}
		events = append(events, event)
	}

	fallback := firstNonZeroTime(info.End, info.Start)
	lastTS := fallback
	for i := 0; i < promptCount; i++ {
		hash, ok := readGrokBuildAgentHostListHash(db, "agentHost:prompt:", i)
		if !ok {
			continue
		}
		raw := blobs[hash]
		var msg grokBuildAgentHostMessage
		if json.Unmarshal(raw, &msg) != nil {
			continue
		}
		text := grokBuildAgentHostMessageText(msg.Content)
		if msg.ProviderOptions.Cursor.IsSummary || strings.Contains(text, "<conversation_summary>") {
			continue
		}

		ts := grokBuildParseDisplayTimestampFromText(text)
		if turn, ok := messageTurn[hash]; ok {
			if ts.IsZero() {
				ts = firstNonZeroTime(turn.Start, turn.End)
			}
		}
		if ts.IsZero() {
			ts = lastTS
		}
		if ts.IsZero() {
			continue
		}
		lastTS = ts

		eventID := strings.TrimSpace(msg.ID)
		if eventID == "" {
			eventID = msg.ProviderOptions.Cursor.ModelProviderMessageID
		}
		if eventID == "" {
			eventID = sessionID + ":prompt:" + strconv.Itoa(i)
		}

		switch msg.Role {
		case "user":
			emitEvent(SessionEvent{
				SessionID: sessionID,
				Source:    grokBuildSource,
				Project:   info.Project,
				Timestamp: ts,
				Role:      "user",
				EventID:   eventID,
			})
		case "assistant":
			emitEvent(SessionEvent{
				SessionID:          sessionID,
				Source:             grokBuildSource,
				Project:            info.Project,
				Timestamp:          ts,
				Role:               "assistant",
				EventID:            eventID,
				HandoffEligible:    true,
				AutonomousActivity: true,
			})
		case "tool":
			emitEvent(SessionEvent{
				SessionID:          sessionID,
				Source:             grokBuildSource,
				Project:            info.Project,
				Timestamp:          ts,
				Role:               "assistant",
				Kind:               "execution",
				Synthetic:          true,
				EventID:            eventID,
				HandoffEligible:    true,
				AutonomousActivity: true,
			})
		}
		if sinkErr != nil {
			return nil, sinkErr
		}
	}

	if sink != nil {
		return &ParseResult{fullReportStored: true, fullReportSource: grokBuildSource}, nil
	}
	return &ParseResult{Events: events}, nil
}

func parseGrokBuildAgentHostLog(daemonRoot, logPath string, sink fullReportFileSink) (*ParseResult, error) {
	sessions := loadGrokBuildAgentHostSessions(daemonRoot)
	turnSession := map[string]grokBuildAgentHostSession{}
	for _, session := range sessions {
		for uuid := range session.Turns {
			turnSession[uuid] = session
		}
	}

	f, err := os.Open(logPath)
	if err != nil {
		return &ParseResult{}, nil
	}
	defer f.Close()

	var entries []TokenEntry
	var sinkErr error
	emitEntry := func(entry TokenEntry) {
		if sinkErr != nil {
			return
		}
		if sink != nil {
			sinkErr = sink.AddEntry(entry)
			return
		}
		entries = append(entries, entry)
	}

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	currentTurn := ""
	for scanner.Scan() {
		line := scanner.Text()
		if match := grokBuildInferenceRE.FindStringSubmatch(line); len(match) == 2 {
			currentTurn = strings.ToLower(match[1])
			continue
		}
		match := grokBuildTokenDetailRE.FindStringSubmatch(line)
		if len(match) != 7 || currentTurn == "" {
			continue
		}
		session, ok := turnSession[currentTurn]
		if !ok {
			continue
		}
		ts := grokBuildParseTime(match[1])
		if ts.IsZero() {
			ts = firstNonZeroTime(session.Turns[currentTurn].End, session.Turns[currentTurn].Start, session.End, session.Start)
		}
		input := grokBuildParseInt(match[3])
		output := grokBuildParseInt(match[4])
		cacheRead := grokBuildParseInt(match[5])
		cacheWrite := grokBuildParseInt(match[6])
		if input < 0 {
			input = 0
		}
		if output < 0 {
			output = 0
		}
		if cacheRead < 0 {
			cacheRead = 0
		}
		if cacheWrite < 0 {
			cacheWrite = 0
		}
		if cacheRead > input {
			cacheRead = input
		}
		uncached := input - cacheRead
		if uncached == 0 && cacheRead == 0 && output == 0 && cacheWrite == 0 {
			continue
		}
		model := strings.TrimSpace(match[2])
		if model == "" {
			model = session.Model
		}
		if model == "" {
			model = "unknown"
		}
		emitEntry(TokenEntry{
			Source:                   grokBuildSource,
			Model:                    model,
			Project:                  session.Project,
			Timestamp:                ts,
			InputTokens:              uncached,
			OutputTokens:             output,
			CachedInputTokens:        cacheRead,
			CacheCreationInputTokens: cacheWrite,
			DedupKey:                 grokBuildSource + ":" + session.ID + ":infer:" + currentTurn + ":" + ts.UTC().Format(time.RFC3339Nano) + ":" + strconv.FormatInt(input, 10) + ":" + strconv.FormatInt(output, 10),
		})
		if sinkErr != nil {
			return nil, sinkErr
		}
	}

	if sink != nil {
		return &ParseResult{fullReportStored: true, fullReportSource: grokBuildSource}, nil
	}
	return &ParseResult{Entries: entries}, nil
}

func loadGrokBuildAgentHostSessions(daemonRoot string) []grokBuildAgentHostSession {
	sessionsDir := filepath.Join(daemonRoot, "sessions")
	entries, err := os.ReadDir(sessionsDir)
	if err != nil {
		return nil
	}
	var sessions []grokBuildAgentHostSession
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		info, err := loadGrokBuildAgentHostSession(filepath.Join(sessionsDir, entry.Name()), daemonRoot, entry.Name())
		if err != nil || info == nil {
			continue
		}
		sessions = append(sessions, *info)
	}
	return sessions
}

func loadGrokBuildAgentHostSession(sessionDir, daemonRoot, sessionID string) (*grokBuildAgentHostSession, error) {
	meta := grokBuildAgentHostMeta{SessionID: sessionID}
	if data, err := os.ReadFile(filepath.Join(sessionDir, "meta.json")); err == nil {
		_ = json.Unmarshal(data, &meta)
	}
	if strings.TrimSpace(meta.SessionID) == "" {
		meta.SessionID = sessionID
	}

	info := &grokBuildAgentHostSession{
		ID:      meta.SessionID,
		Project: grokBuildProjectFromWorkspace(meta.WorkspacePaths),
		Model:   grokBuildAgentHostRequestedModel(daemonRoot, meta.SessionID),
		Start:   grokBuildMillisTime(meta.CreatedAtMs),
		End:     grokBuildMillisTime(meta.UpdatedAtMs),
		Turns:   map[string]grokBuildAgentHostTurn{},
	}

	db, err := openGrokBuildSQLite(filepath.Join(sessionDir, "session.sqlite"))
	if err != nil {
		return info, err
	}
	defer db.Close()

	blobs, err := readGrokBuildAgentHostBlobs(db)
	if err != nil {
		return info, err
	}
	manifest, _ := readGrokBuildAgentHostManifest(db)
	if info.Start.IsZero() {
		info.Start = grokBuildMillisTime(manifest.CreatedAtMs)
	}
	turnCount := manifest.ListHeads.Turns
	if turnCount <= 0 {
		turnCount = grokBuildAgentHostListCount(db, "agentHost:turns:")
	}
	for i := 0; i < turnCount; i++ {
		hash, ok := readGrokBuildAgentHostListHash(db, "agentHost:turns:", i)
		if !ok {
			continue
		}
		turn := parseGrokBuildAgentHostTurn(blobs[hash])
		if turn.UUID == "" {
			continue
		}
		info.Turns[strings.ToLower(turn.UUID)] = turn
	}
	if root := grokBuildDecodeRootBlob(blobs[strings.ToLower(manifest.LatestRootBlobIDHex)]); root.LastTurn != "" {
		turn := parseGrokBuildAgentHostTurn(blobs[strings.ToLower(root.LastTurn)])
		if turn.UUID != "" {
			info.Turns[strings.ToLower(turn.UUID)] = turn
		}
	}
	if info.Model == "" {
		info.Model = "unknown"
	}
	return info, nil
}

func grokBuildAgentHostRequestedModel(daemonRoot, sessionID string) string {
	dbPath := filepath.Join(daemonRoot, "data.sqlite")
	if !fileExists(dbPath) {
		return ""
	}
	db, err := openGrokBuildSQLite(dbPath)
	if err != nil {
		return ""
	}
	defer db.Close()

	var raw any
	err = db.QueryRow(`SELECT value FROM cursorDiskKV WHERE key = ?`, "agentHostDaemon:requestedModel:"+sessionID).Scan(&raw)
	if err != nil {
		return ""
	}
	return grokBuildProtobufFirstString(grokSQLBytes(raw))
}

func openGrokBuildSQLite(path string) (*sql.DB, error) {
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}
	db, err := sql.Open(sqliteDriver, uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func readGrokBuildAgentHostManifest(db *sql.DB) (grokBuildAgentHostManifest, error) {
	var raw any
	var manifest grokBuildAgentHostManifest
	if err := db.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, "agentHost:sessionManifest").Scan(&raw); err != nil {
		return manifest, err
	}
	err := json.Unmarshal(grokSQLBytes(raw), &manifest)
	return manifest, err
}

func readGrokBuildAgentHostBlobs(db *sql.DB) (map[string][]byte, error) {
	rows, err := db.Query(`SELECT key, value FROM cursorDiskKV WHERE key LIKE 'agentKv:blob:%'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	blobs := map[string][]byte{}
	for rows.Next() {
		var key string
		var raw any
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		blobs[strings.ToLower(strings.TrimPrefix(key, "agentKv:blob:"))] = grokSQLBytes(raw)
	}
	return blobs, rows.Err()
}

func grokBuildAgentHostListCount(db *sql.DB, prefix string) int {
	rows, err := db.Query(`SELECT key FROM cursorDiskKV WHERE key LIKE ?`, prefix+"%")
	if err != nil {
		return 0
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		count++
	}
	return count
}

func readGrokBuildAgentHostListHash(db *sql.DB, prefix string, index int) (string, bool) {
	var raw any
	key := prefix + fmtGrokBuildIndex(index)
	if err := db.QueryRow(`SELECT value FROM cursorDiskKV WHERE key = ?`, key).Scan(&raw); err != nil {
		return "", false
	}
	return grokBuildBlobHash(grokSQLBytes(raw)), true
}

func grokBuildBlobHash(raw []byte) string {
	if len(raw) == 32 {
		return hex.EncodeToString(raw)
	}
	s := strings.TrimSpace(string(raw))
	if len(s) == 64 {
		return strings.ToLower(s)
	}
	return hex.EncodeToString(raw)
}

func grokBuildDecodeRootBlob(raw []byte) grokBuildAgentHostRoot {
	var root grokBuildAgentHostRoot
	payload := raw
	if len(raw) >= 5 && raw[4] == '{' {
		n := int(binary.LittleEndian.Uint32(raw[:4]))
		if n > 0 && 4+n <= len(raw) {
			payload = raw[4 : 4+n]
		}
	}
	_ = json.Unmarshal(payload, &root)
	return root
}

func parseGrokBuildAgentHostTurn(raw []byte) grokBuildAgentHostTurn {
	var turn grokBuildAgentHostTurn
	body := raw
	grokBuildWalkPB(raw, func(num protowire.Number, typ protowire.Type, field []byte) {
		if num == 1 && typ == protowire.BytesType {
			if v, n := protowire.ConsumeBytes(field); n >= 0 {
				body = v
			}
		}
	})
	grokBuildWalkPB(body, func(num protowire.Number, typ protowire.Type, field []byte) {
		switch {
		case (num == 1 || num == 2) && typ == protowire.BytesType:
			if v, n := protowire.ConsumeBytes(field); n >= 0 && len(v) == 32 {
				turn.MessageID = append(turn.MessageID, hex.EncodeToString(v))
			}
		case num == 3 && typ == protowire.BytesType:
			if v, n := protowire.ConsumeBytes(field); n >= 0 {
				turn.UUID = string(v)
			}
		case num == 17 && typ == protowire.BytesType:
			if v, n := protowire.ConsumeBytes(field); n >= 0 {
				grokBuildWalkPB(v, func(tnum protowire.Number, ttyp protowire.Type, tfield []byte) {
					switch {
					case tnum == 1 && ttyp == protowire.BytesType && turn.UUID == "":
						if id, n := protowire.ConsumeBytes(tfield); n >= 0 {
							turn.UUID = string(id)
						}
					case tnum == 3 && ttyp == protowire.VarintType:
						if ms, n := protowire.ConsumeVarint(tfield); n >= 0 {
							turn.Start = grokBuildMillisTime(int64(ms))
						}
					case tnum == 4 && ttyp == protowire.VarintType:
						if ms, n := protowire.ConsumeVarint(tfield); n >= 0 {
							turn.End = grokBuildMillisTime(int64(ms))
						}
					}
				})
			}
		}
	})
	return turn
}

func grokBuildWalkPB(data []byte, fn func(num protowire.Number, typ protowire.Type, field []byte)) {
	for len(data) > 0 {
		num, typ, n := protowire.ConsumeTag(data)
		if n < 0 {
			return
		}
		data = data[n:]
		vlen := protowire.ConsumeFieldValue(num, typ, data)
		if vlen < 0 {
			return
		}
		fn(num, typ, data[:vlen])
		data = data[vlen:]
	}
}

func grokBuildProtobufFirstString(data []byte) string {
	var out string
	grokBuildWalkPB(data, func(num protowire.Number, typ protowire.Type, field []byte) {
		if out != "" || typ != protowire.BytesType {
			return
		}
		if v, n := protowire.ConsumeBytes(field); n >= 0 {
			out = string(v)
		}
	})
	return strings.TrimSpace(out)
}

func grokBuildAgentHostMessageText(content json.RawMessage) string {
	if len(content) == 0 {
		return ""
	}
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &parts) != nil {
		return ""
	}
	var b strings.Builder
	for _, part := range parts {
		if part.Text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(part.Text)
	}
	return b.String()
}

func grokBuildParseDisplayTimestampFromText(text string) time.Time {
	match := grokBuildTimestampTagRE.FindStringSubmatch(text)
	if len(match) != 2 {
		return time.Time{}
	}
	return grokBuildParseDisplayTimestamp(match[1])
}

func grokBuildParseDisplayTimestamp(value string) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}
	}
	if ts := grokBuildParseTime(value); !ts.IsZero() {
		return ts
	}
	match := grokBuildDisplayTimeRE.FindStringSubmatch(value)
	if len(match) != 5 {
		return time.Time{}
	}
	loc := time.UTC
	if match[3] != "" {
		hours, err := strconv.Atoi(match[3])
		if err != nil {
			return time.Time{}
		}
		mins := 0
		if match[4] != "" {
			mins, err = strconv.Atoi(match[4])
			if err != nil {
				return time.Time{}
			}
		}
		offset := hours * 3600
		if hours < 0 {
			offset -= mins * 60
		} else {
			offset += mins * 60
		}
		loc = time.FixedZone("UTC"+match[3], offset)
	}
	for _, layout := range []string{"Monday, Jan 2, 2006, 3:04 PM", "Monday, January 2, 2006, 3:04 PM"} {
		if ts, err := time.ParseInLocation(layout, match[1], loc); err == nil {
			return ts.UTC()
		}
	}
	return time.Time{}
}

func grokBuildProjectFromWorkspace(paths []string) string {
	for _, raw := range paths {
		cleaned := path.Clean(strings.ReplaceAll(strings.TrimSpace(raw), `\`, "/"))
		if cleaned == "." || cleaned == "/" || cleaned == "" {
			continue
		}
		base := path.Base(cleaned)
		if base != "." && base != "/" && base != "" {
			return base
		}
	}
	return "unknown"
}

func grokBuildMillisTime(ms int64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.Unix(0, ms*int64(time.Millisecond)).UTC()
}

func grokBuildParseInt(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func grokSQLBytes(v any) []byte {
	switch t := v.(type) {
	case nil:
		return nil
	case []byte:
		return t
	case string:
		return []byte(t)
	default:
		return nil
	}
}

// agent-host list keys are zero-padded to 12 digits: agentHost:prompt:000000000000.
func fmtGrokBuildIndex(index int) string {
	s := strconv.Itoa(index)
	if len(s) >= 12 {
		return s
	}
	return strings.Repeat("0", 12-len(s)) + s
}
