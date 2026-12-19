package agents

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	openCodeSource = "opencode"
)

func openCodeBaseDirs(home string) []string {
	var dirs []string
	for _, env := range []string{"DECADE_COLLECTOR_OPENCODE_DIRS", "OPENCODE_DATA_DIR", "OPENCODE_DATA"} {
		if raw := strings.TrimSpace(os.Getenv(env)); raw != "" {
			dirs = appendPathList(dirs, parsePathList(raw, nil)...)
		}
	}
	if len(dirs) > 0 {
		return dirs
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		if dir := filepath.Join(xdg, "opencode"); fileExists(dir) {
			dirs = appendPathList(dirs, dir)
		}
	}
	if home != "" {
		if dir := filepath.Join(home, ".local", "share", "opencode"); fileExists(dir) {
			dirs = appendPathList(dirs, dir)
		}
		hostDirs := currentHostDirectories(home)
		if dir := applicationDataDir(hostDirs.ApplicationDataRoot, "opencode"); dir != "" && fileExists(dir) {
			dirs = appendPathList(dirs, dir)
		}
	}
	return dirs
}

func openCodeDiscoverFiles(home string) (dbFiles []string, legacyDirs []string) {
	if explicitDB := strings.TrimSpace(os.Getenv("OPENCODE_DB")); explicitDB != "" {
		for _, p := range parsePathList(explicitDB, nil) {
			if fileExists(p) {
				dbFiles = appendPathList(dbFiles, p)
			}
		}
	}
	for _, baseDir := range openCodeBaseDirs(home) {
		matches, _ := filepath.Glob(filepath.Join(baseDir, "opencode*.db"))
		for _, p := range filterSQLitePrimaryFiles(matches) {
			dbFiles = appendPathList(dbFiles, p)
		}
		storageDir := filepath.Join(baseDir, "storage", "message")
		if fileExists(storageDir) {
			legacyDirs = appendPathList(legacyDirs, storageDir)
		}
	}
	return dbFiles, legacyDirs
}

func ParseOpenCodeWithOptions(opts scanOptions) (*ParseResult, error) {
	home, _ := os.UserHomeDir()
	dbFiles, legacyDirs := openCodeDiscoverFiles(home)
	if len(dbFiles) == 0 && len(legacyDirs) == 0 {
		return &ParseResult{}, nil
	}

	if opts.FullReportStore != nil && opts.FullScan {
		return parseOpenCodeToFullReportStore(dbFiles, legacyDirs, openCodeSource, nil, "v2", opts)
	}

	var files []scanFile
	for _, dbPath := range dbFiles {
		files = append(files, openCodeScanFile(dbPath, nil, "v2"))
	}
	// Dual-read SQLite AND legacy JSON message files so sessions not migrated
	// into opencode.db are preserved; overlapping message IDs collapse below.
	for _, storageDir := range legacyDirs {
		files = append(files, openCodeLegacyMessageScanFiles(storageDir, openCodeSource, nil)...)
	}
	if len(files) == 0 {
		return &ParseResult{}, nil
	}

	result, err := parseSourceFilesWithCache(openCodeSource, files, opts)
	if err != nil {
		return nil, err
	}
	if result != nil {
		result.Entries = dedupeTokenEntriesByKey(result.Entries)
	}
	return result, nil
}

// SQLite can commit changes to a WAL without touching the main file.
// Only reuse snapshots from standalone databases while they remain standalone.
func standaloneSQLite(path string) bool {
	for _, suffix := range []string{"-wal", "-journal"} {
		if _, err := os.Stat(path + suffix); !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

func openCodeScanFile(path string, sessions map[string]bool, fingerprint string) scanFile {
	key, _ := json.Marshal(fingerprint)
	return scanFile{
		Path: path,
		CanReuse: func(state json.RawMessage) bool {
			return string(state) == string(key) && standaloneSQLite(path)
		},
		Parse: func() (*ParseResult, error) {
			standalone := standaloneSQLite(path)
			entries, events, err := readOpenCodeDB(path, openCodeSource, sessions)
			if err != nil {
				return nil, err
			}
			result := &ParseResult{Entries: entries, Events: events}
			if standalone && standaloneSQLite(path) {
				result.CacheState = key
			}
			return result, nil
		},
	}
}

func filterSQLitePrimaryFiles(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if strings.HasSuffix(path, "-wal") || strings.HasSuffix(path, "-shm") {
			continue
		}
		out = append(out, path)
	}
	return out
}

func parseOpenCodeToFullReportStore(dbFiles, legacyDirs []string, defaultSource string, sessionOverrides map[string]bool, extraFingerprint string, opts scanOptions) (*ParseResult, error) {
	files := make([]scanFile, 0, len(dbFiles))
	for _, dbPath := range dbFiles {
		path := dbPath
		files = append(files, scanFile{
			Path: path,
			Parse: func() (*ParseResult, error) {
				entries, events := parseOpenCodeDBWithSource(path, defaultSource, sessionOverrides)
				return &ParseResult{Entries: dedupeTokenEntriesByKey(entries), Events: events}, nil
			},
			ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
				return nil, parseOpenCodeDBWithSourceToSink(path, defaultSource, sessionOverrides, sink, nil)
			},
			FullReportSemanticKey: extraFingerprint,
		})
	}
	for _, storageDir := range legacyDirs {
		files = append(files, openCodeLegacyMessageScanFiles(storageDir, defaultSource, sessionOverrides)...)
	}
	if len(files) == 0 {
		return &ParseResult{fullReportStored: true, fullReportSource: defaultSource}, nil
	}
	return parseSourceFilesToFullReportStore(defaultSource, files, opts)
}

func openCodeLegacyMessageScanFiles(storageDir, defaultSource string, sessionOverrides map[string]bool) []scanFile {
	var files []scanFile
	sessionDirs, _ := os.ReadDir(storageDir)
	for _, sess := range sessionDirs {
		if !sess.IsDir() {
			continue
		}
		sessionID := sess.Name()
		msgDir := filepath.Join(storageDir, sessionID)
		msgFiles, _ := os.ReadDir(msgDir)
		for _, f := range msgFiles {
			if !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			path := filepath.Join(msgDir, f.Name())
			sid := sessionID
			files = append(files, scanFile{
				Path: path,
				Parse: func() (*ParseResult, error) {
					entries, events := parseOpenCodeMessageFileWithSource(path, sid, defaultSource, sessionOverrides)
					return &ParseResult{Entries: entries, Events: events}, nil
				},
				ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
					return nil, parseOpenCodeMessageFileWithSourceToSink(path, sid, defaultSource, sessionOverrides, sink)
				},
			})
		}
	}
	return files
}

func parseOpenCodeDBWithSourceToSink(dbPath, defaultSource string, sessionOverrides map[string]bool, sink fullReportFileSink, normalize func(TokenEntry) TokenEntry) error {
	db, err := sql.Open(sqliteDriver, dbPath+"?mode=ro")
	if err != nil {
		return nil
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	count, err := parseOpenCodeCurrentDBToSink(db, defaultSource, sessionOverrides, sink, normalize)
	if count > 0 {
		return err
	}
	if err != nil && !openCodeIsMissingSQLiteSchemaError(err) {
		return err
	}
	count, err = parseOpenCodeLegacyDBToSink(db, defaultSource, sessionOverrides, sink, normalize)
	if count > 0 {
		return err
	}
	if err != nil && !openCodeIsMissingSQLiteSchemaError(err) {
		return err
	}
	return nil
}

func parseOpenCodeDBWithSource(dbPath, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, []SessionEvent) {
	entries, events, _ := readOpenCodeDB(dbPath, defaultSource, sessionOverrides)
	return entries, events
}

func readOpenCodeDB(dbPath, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, []SessionEvent, error) {
	db, err := sql.Open(sqliteDriver, dbPath+"?mode=ro")
	if err != nil {
		return nil, nil, err
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	entries, events, currentErr := parseOpenCodeCurrentDB(db, defaultSource, sessionOverrides)
	if currentErr == nil && (len(entries) > 0 || len(events) > 0) {
		return entries, events, nil
	}
	legacy, legacyEvents, err := parseOpenCodeLegacyDB(db, defaultSource, sessionOverrides)
	if currentErr == nil && openCodeIsMissingSQLiteSchemaError(err) {
		return entries, events, nil
	}
	return legacy, legacyEvents, err
}

func openCodeSourceForSession(_ string, defaultSource string, _ map[string]bool) string {
	if defaultSource != "" {
		return defaultSource
	}
	return openCodeSource
}

type openCodeTokens struct {
	Input     int64 `json:"input"`
	Output    int64 `json:"output"`
	Reasoning int64 `json:"reasoning"`
	Cache     struct {
		Read  int64 `json:"read"`
		Write int64 `json:"write"`
	} `json:"cache"`
}

type openCodeMessageData struct {
	Role       string          `json:"role"`
	ModelID    string          `json:"modelID"`
	ProviderID string          `json:"providerID"`
	Tokens     *openCodeTokens `json:"tokens"`
	Time       struct {
		Created int64 `json:"created"`
	} `json:"time"`
	Path struct {
		CWD  string `json:"cwd"`
		Root string `json:"root"`
	} `json:"path"`
}

func parseOpenCodeCurrentDB(db *sql.DB, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, []SessionEvent, error) {
	// Detect which optional columns exist on the session table.
	hasSessionPath := openCodeColumnExists(db, "session", "path")
	hasSessionModel := openCodeColumnExists(db, "session", "model")
	messageRows, err := prepareOpenCodeCurrentMessageRows(db)
	if err != nil {
		return nil, nil, err
	}
	defer messageRows.close(db)

	// Build SELECT dynamically to avoid "no such column" errors on older schemas.
	selectCols := `
		` + messageRows.messageDedupKeyExpr("m") + `,
		COALESCE(m.session_id, ''),
		COALESCE(m.time_created, 0),
		COALESCE(m.data, '{}'),
		COALESCE(s.directory, '')`
	if hasSessionPath {
		selectCols += `,
		COALESCE(s.path, '')`
	}
	if hasSessionModel {
		selectCols += `,
		COALESCE(s.model, '')`
	}

	rows, err := db.Query(`SELECT ` + selectCols + `
		FROM ` + messageRows.from("m") + `
		LEFT JOIN session s ON s.id = m.session_id
		ORDER BY ` + messageRows.orderBy("m") + `
	`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var entries []TokenEntry
	var events []SessionEvent
	detailTokenSessions := make(map[string]bool)
	sessionHasEvents := make(map[string]bool)
	sessionProjects := make(map[string]string)

	for rows.Next() {
		var messageID, sessionID, dataJSON, sessionDirectory, sessionPath, sessionModelJSON string
		var rowCreatedAt int64
		scanArgs := []interface{}{&messageID, &sessionID, &rowCreatedAt, &dataJSON, &sessionDirectory}
		if hasSessionPath {
			scanArgs = append(scanArgs, &sessionPath)
		}
		if hasSessionModel {
			scanArgs = append(scanArgs, &sessionModelJSON)
		}
		if rows.Scan(scanArgs...) != nil {
			continue
		}

		var msg openCodeMessageData
		if json.Unmarshal([]byte(dataJSON), &msg) != nil {
			continue
		}
		if msg.Role != "user" && msg.Role != "assistant" {
			continue
		}

		createdAt := msg.Time.Created
		if createdAt == 0 {
			createdAt = rowCreatedAt
		}
		if createdAt == 0 {
			continue
		}

		ts := openCodeUnixTime(createdAt)
		project := openCodeProjectName(msg.Path.Root, msg.Path.CWD)
		if project != "unknown" {
			sessionProjects[sessionID] = project
		} else {
			project = openCodeProjectName(sessionPath, sessionDirectory)
			if project != "unknown" && sessionProjects[sessionID] == "" {
				sessionProjects[sessionID] = project
			}
		}
		source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
		events = append(events, SessionEvent{
			SessionID: sessionID,
			Source:    source,
			Project:   project,
			Timestamp: ts,
			Role:      msg.Role,
		})
		sessionHasEvents[sessionID] = true

		if msg.Role != "assistant" || msg.Tokens == nil {
			continue
		}
		model := msg.ModelID
		if model == "" {
			model = openCodeSessionModelID(sessionModelJSON)
		}
		if model == "" {
			model = "unknown"
		}
		if entry, ok := openCodeTokenEntry(source, *msg.Tokens, model, project, ts, messageID); ok {
			entries = append(entries, entry)
			detailTokenSessions[sessionID] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	partEntries, partProjects, partSessions, partErr := parseOpenCodeCurrentPartTokens(db, messageRows, defaultSource, sessionOverrides)
	if partErr != nil && !openCodeIsMissingSQLiteSchemaError(partErr) {
		logf("  opencode: current part token query failed: %v", partErr)
	}
	entries = append(entries, partEntries...)
	for sessionID, project := range partProjects {
		if project != "unknown" {
			sessionProjects[sessionID] = project
		}
	}
	for sessionID := range partSessions {
		detailTokenSessions[sessionID] = true
	}

	sessionEntries, sessionEvents, aggregateProjects, sessionErr := parseOpenCodeCurrentSessionAggregates(db, detailTokenSessions, sessionHasEvents, defaultSource, sessionOverrides)
	if sessionErr != nil && !openCodeIsMissingSQLiteSchemaError(sessionErr) {
		logf("  opencode: current session aggregate query failed: %v", sessionErr)
	}
	entries = append(entries, sessionEntries...)
	events = append(events, sessionEvents...)
	for sessionID, project := range aggregateProjects {
		if project != "unknown" && sessionProjects[sessionID] == "" {
			sessionProjects[sessionID] = project
		}
	}

	skillEntries, skillProjects, skillErr := parseOpenCodeCurrentSkillParts(db, messageRows, defaultSource, sessionOverrides)
	if skillErr != nil && !openCodeIsMissingSQLiteSchemaError(skillErr) {
		logf("  opencode: current skill part query failed: %v", skillErr)
	}
	entries = append(entries, skillEntries...)
	for sessionID, project := range skillProjects {
		if project != "unknown" && sessionProjects[sessionID] == "" {
			sessionProjects[sessionID] = project
		}
	}

	for i := range events {
		if project := sessionProjects[events[i].SessionID]; project != "" {
			events[i].Project = project
		}
	}

	return entries, events, nil
}

func parseOpenCodeCurrentDBToSink(db *sql.DB, defaultSource string, sessionOverrides map[string]bool, sink fullReportFileSink, normalize func(TokenEntry) TokenEntry) (int, error) {
	hasSessionPath := openCodeColumnExists(db, "session", "path")
	hasSessionModel := openCodeColumnExists(db, "session", "model")
	messageRows, err := prepareOpenCodeCurrentMessageRows(db)
	if err != nil {
		return 0, err
	}
	defer messageRows.close(db)
	sessionState, err := collectOpenCodeCurrentSessionState(db, defaultSource, messageRows)
	if err != nil {
		return 0, err
	}
	emitCount := 0
	emitEntry := func(entry TokenEntry) error {
		if normalize != nil {
			entry = normalize(entry)
		}
		emitCount++
		return sink.AddEntry(entry)
	}
	emitEvent := func(event SessionEvent) error {
		event.Project = sessionState.resolve(event.SessionID, event.Project)
		emitCount++
		return sink.AddEvent(event)
	}

	selectCols := `
		` + messageRows.messageDedupKeyExpr("m") + `,
		COALESCE(m.session_id, ''),
		COALESCE(m.time_created, 0),
		COALESCE(m.data, '{}'),
		COALESCE(s.directory, '')`
	if hasSessionPath {
		selectCols += `,
		COALESCE(s.path, '')`
	}
	if hasSessionModel {
		selectCols += `,
		COALESCE(s.model, '')`
	}

	rows, err := db.Query(`SELECT ` + selectCols + `
		FROM ` + messageRows.from("m") + `
		LEFT JOIN session s ON s.id = m.session_id
		ORDER BY ` + messageRows.orderBy("m") + `
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	for rows.Next() {
		var messageID, sessionID, dataJSON, sessionDirectory, sessionPath, sessionModelJSON string
		var rowCreatedAt int64
		scanArgs := []interface{}{&messageID, &sessionID, &rowCreatedAt, &dataJSON, &sessionDirectory}
		if hasSessionPath {
			scanArgs = append(scanArgs, &sessionPath)
		}
		if hasSessionModel {
			scanArgs = append(scanArgs, &sessionModelJSON)
		}
		if rows.Scan(scanArgs...) != nil {
			continue
		}
		var msg openCodeMessageData
		if json.Unmarshal([]byte(dataJSON), &msg) != nil {
			continue
		}
		if msg.Role != "user" && msg.Role != "assistant" {
			continue
		}

		createdAt := msg.Time.Created
		if createdAt == 0 {
			createdAt = rowCreatedAt
		}
		if createdAt == 0 {
			continue
		}

		ts := openCodeUnixTime(createdAt)
		project := openCodeProjectName(msg.Path.Root, msg.Path.CWD)
		if project == "unknown" {
			project = openCodeProjectName(sessionPath, sessionDirectory)
		}
		source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
		if err := emitEvent(SessionEvent{
			SessionID: sessionID,
			Source:    source,
			Project:   project,
			Timestamp: ts,
			Role:      msg.Role,
		}); err != nil {
			return emitCount, err
		}
		if msg.Role != "assistant" || msg.Tokens == nil {
			continue
		}
		model := msg.ModelID
		if model == "" {
			model = openCodeSessionModelID(sessionModelJSON)
		}
		if model == "" {
			model = "unknown"
		}
		if entry, ok := openCodeTokenEntry(source, *msg.Tokens, model, project, ts, messageID); ok {
			if err := emitEntry(entry); err != nil {
				return emitCount, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return emitCount, err
	}

	partErr := parseOpenCodeCurrentPartTokensToSink(db, messageRows, defaultSource, sessionOverrides, emitEntry)
	if partErr != nil && !openCodeIsMissingSQLiteSchemaError(partErr) {
		logf("  opencode: current part token query failed: %v", partErr)
	}

	sessionErr := parseOpenCodeCurrentSessionAggregatesToSink(db, sessionState, defaultSource, sessionOverrides, emitEntry, emitEvent)
	if sessionErr != nil && !openCodeIsMissingSQLiteSchemaError(sessionErr) {
		logf("  opencode: current session aggregate query failed: %v", sessionErr)
	}

	skillErr := parseOpenCodeCurrentSkillPartsToSink(db, messageRows, defaultSource, sessionOverrides, emitEntry)
	if skillErr != nil && !openCodeIsMissingSQLiteSchemaError(skillErr) {
		logf("  opencode: current skill part query failed: %v", skillErr)
	}

	return emitCount, nil
}

func parseOpenCodeCurrentPartTokens(db *sql.DB, messageRows *openCodeCurrentMessageRowSet, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, map[string]string, map[string]bool, error) {
	hasSessionPath := openCodeColumnExists(db, "session", "path")
	hasSessionModel := openCodeColumnExists(db, "session", "model")

	selectCols := `
		COALESCE(p.id, ''),
		COALESCE(p.message_id, ''),
		COALESCE(p.session_id, ''),
		COALESCE(p.time_created, 0),
		COALESCE(p.data, '{}'),
		COALESCE(m.time_created, 0),
		COALESCE(m.data, '{}'),
		COALESCE(s.directory, '')`
	if hasSessionPath {
		selectCols += `,
		COALESCE(s.path, '')`
	}
	if hasSessionModel {
		selectCols += `,
		COALESCE(s.model, '')`
	}

	rows, err := db.Query(`SELECT ` + selectCols + `
		FROM part p
		` + messageRows.joinOnMessageID("m", "p") + `
		LEFT JOIN session s ON s.id = p.session_id
		WHERE json_type(p.data, '$.tokens') = 'object'
		ORDER BY p.time_created, p.id
	`)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()

	var entries []TokenEntry
	sessionProjects := make(map[string]string)
	detailTokenSessions := make(map[string]bool)

	for rows.Next() {
		var partID, messageID, sessionID, partJSON, messageJSON, sessionDirectory, sessionPath, sessionModelJSON string
		var rowCreatedAt, messageCreatedAt int64
		scanArgs := []interface{}{&partID, &messageID, &sessionID, &rowCreatedAt, &partJSON, &messageCreatedAt, &messageJSON, &sessionDirectory}
		if hasSessionPath {
			scanArgs = append(scanArgs, &sessionPath)
		}
		if hasSessionModel {
			scanArgs = append(scanArgs, &sessionModelJSON)
		}
		if rows.Scan(scanArgs...) != nil {
			continue
		}

		var part, msg openCodeMessageData
		if json.Unmarshal([]byte(partJSON), &part) != nil {
			continue
		}
		if json.Unmarshal([]byte(messageJSON), &msg) != nil {
			msg = openCodeMessageData{}
		}
		if messageID != "" && openCodeMessageHasDetailTokens(msg, messageCreatedAt) {
			continue
		}
		if part.Tokens == nil {
			continue
		}

		role := msg.Role
		if role == "" {
			role = part.Role
		}
		if role != "" && role != "assistant" {
			continue
		}

		createdAt := part.Time.Created
		if createdAt == 0 {
			createdAt = msg.Time.Created
		}
		if createdAt == 0 {
			createdAt = rowCreatedAt
		}
		if createdAt == 0 {
			continue
		}

		project := openCodeProjectName(part.Path.Root, part.Path.CWD, msg.Path.Root, msg.Path.CWD, sessionPath, sessionDirectory)
		if project != "unknown" {
			sessionProjects[sessionID] = project
		}

		model := part.ModelID
		if model == "" {
			model = msg.ModelID
		}
		if model == "" {
			model = openCodeSessionModelID(sessionModelJSON)
		}
		if model == "" {
			model = "unknown"
		}

		source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
		if entry, ok := openCodeTokenEntry(source, *part.Tokens, model, project, openCodeUnixTime(createdAt), "part:"+partID); ok {
			entries = append(entries, entry)
			detailTokenSessions[sessionID] = true
		}
	}

	return entries, sessionProjects, detailTokenSessions, rows.Err()
}

func parseOpenCodeCurrentPartTokensToSink(db *sql.DB, messageRows *openCodeCurrentMessageRowSet, defaultSource string, sessionOverrides map[string]bool, emitEntry func(TokenEntry) error) error {
	hasSessionPath := openCodeColumnExists(db, "session", "path")
	hasSessionModel := openCodeColumnExists(db, "session", "model")

	selectCols := `
		COALESCE(p.id, ''),
		COALESCE(p.message_id, ''),
		COALESCE(p.session_id, ''),
		COALESCE(p.time_created, 0),
		COALESCE(p.data, '{}'),
		COALESCE(m.time_created, 0),
		COALESCE(m.data, '{}'),
		COALESCE(s.directory, '')`
	if hasSessionPath {
		selectCols += `,
		COALESCE(s.path, '')`
	}
	if hasSessionModel {
		selectCols += `,
		COALESCE(s.model, '')`
	}

	rows, err := db.Query(`SELECT ` + selectCols + `
		FROM part p
		` + messageRows.joinOnMessageID("m", "p") + `
		LEFT JOIN session s ON s.id = p.session_id
		WHERE json_type(p.data, '$.tokens') = 'object'
		ORDER BY p.time_created, p.id
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var partID, messageID, sessionID, partJSON, messageJSON, sessionDirectory, sessionPath, sessionModelJSON string
		var rowCreatedAt, messageCreatedAt int64
		scanArgs := []interface{}{&partID, &messageID, &sessionID, &rowCreatedAt, &partJSON, &messageCreatedAt, &messageJSON, &sessionDirectory}
		if hasSessionPath {
			scanArgs = append(scanArgs, &sessionPath)
		}
		if hasSessionModel {
			scanArgs = append(scanArgs, &sessionModelJSON)
		}
		if rows.Scan(scanArgs...) != nil {
			continue
		}
		var part, msg openCodeMessageData
		if json.Unmarshal([]byte(partJSON), &part) != nil {
			continue
		}
		if json.Unmarshal([]byte(messageJSON), &msg) != nil {
			msg = openCodeMessageData{}
		}
		if messageID != "" && openCodeMessageHasDetailTokens(msg, messageCreatedAt) {
			continue
		}
		if part.Tokens == nil {
			continue
		}

		role := msg.Role
		if role == "" {
			role = part.Role
		}
		if role != "" && role != "assistant" {
			continue
		}

		createdAt := part.Time.Created
		if createdAt == 0 {
			createdAt = msg.Time.Created
		}
		if createdAt == 0 {
			createdAt = rowCreatedAt
		}
		if createdAt == 0 {
			continue
		}

		project := openCodeProjectName(part.Path.Root, part.Path.CWD, msg.Path.Root, msg.Path.CWD, sessionPath, sessionDirectory)

		model := part.ModelID
		if model == "" {
			model = msg.ModelID
		}
		if model == "" {
			model = openCodeSessionModelID(sessionModelJSON)
		}
		if model == "" {
			model = "unknown"
		}

		source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
		if entry, ok := openCodeTokenEntry(source, *part.Tokens, model, project, openCodeUnixTime(createdAt), "part:"+partID); ok {
			if err := emitEntry(entry); err != nil {
				return err
			}
		}
	}
	return rows.Err()
}

// parseOpenCodeCurrentSkillParts scans the part table for skill-invocation parts
// (data.tool == "skill") and emits count-only TokenEntries — one per skill part,
// with no token totals — attributed to the same (source, model, project,
// half-hour) bucket the part's message/session would land in. The skill name is
// read from data.state.input.name (fallback data.input.name).
//
// This is skills-only by design: token totals continue to come from the token
// parsing paths above, so a skill part never double-counts tokens. Each entry's
// presence Skills list carries the counted skill name (§4.1 invariant) so the
// backend MV — which expands unnest(skills) and reads skill_counts ->> skill —
// can attribute the invocation.
func parseOpenCodeCurrentSkillParts(db *sql.DB, messageRows *openCodeCurrentMessageRowSet, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, map[string]string, error) {
	hasSessionPath := openCodeColumnExists(db, "session", "path")
	hasSessionModel := openCodeColumnExists(db, "session", "model")

	selectCols := `
		COALESCE(p.id, ''),
		COALESCE(p.session_id, ''),
		COALESCE(p.time_created, 0),
		COALESCE(json_extract(p.data, '$.state.input.name'), json_extract(p.data, '$.input.name'), ''),
		COALESCE(m.data, '{}'),
		COALESCE(s.directory, '')`
	if hasSessionPath {
		selectCols += `,
		COALESCE(s.path, '')`
	}
	if hasSessionModel {
		selectCols += `,
		COALESCE(s.model, '')`
	}

	rows, err := db.Query(`SELECT ` + selectCols + `
		FROM part p
		` + messageRows.joinOnMessageID("m", "p") + `
		LEFT JOIN session s ON s.id = p.session_id
		WHERE json_extract(p.data, '$.tool') = 'skill'
		ORDER BY p.time_created, p.id
	`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var entries []TokenEntry
	sessionProjects := make(map[string]string)

	for rows.Next() {
		var partID, sessionID, skillName, messageJSON, sessionDirectory, sessionPath, sessionModelJSON string
		var rowCreatedAt int64
		scanArgs := []interface{}{&partID, &sessionID, &rowCreatedAt, &skillName, &messageJSON, &sessionDirectory}
		if hasSessionPath {
			scanArgs = append(scanArgs, &sessionPath)
		}
		if hasSessionModel {
			scanArgs = append(scanArgs, &sessionModelJSON)
		}
		if rows.Scan(scanArgs...) != nil {
			continue
		}

		skill := normalizeSkillName(skillName)
		if skill == "" {
			continue
		}

		var msg openCodeMessageData
		if json.Unmarshal([]byte(messageJSON), &msg) != nil {
			msg = openCodeMessageData{}
		}

		createdAt := rowCreatedAt
		if createdAt == 0 {
			createdAt = msg.Time.Created
		}
		if createdAt == 0 {
			continue
		}

		project := openCodeProjectName(msg.Path.Root, msg.Path.CWD, sessionPath, sessionDirectory)
		if project != "unknown" {
			sessionProjects[sessionID] = project
		}

		model := msg.ModelID
		if model == "" {
			model = openCodeSessionModelID(sessionModelJSON)
		}
		if model == "" {
			model = "unknown"
		}

		source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
		counts := map[string]int{skill: 1}
		dedupKey := ""
		if partID != "" {
			dedupKey = source + ":skill:" + partID
		}
		entries = append(entries, TokenEntry{
			Source:      source,
			Model:       model,
			Project:     project,
			Skills:      skillNames(counts),
			SkillCounts: counts,
			Timestamp:   openCodeUnixTime(createdAt),
			// Skill parts carry no token usage; tokens come from the token paths.
			DedupKey: dedupKey,
		})
	}

	return entries, sessionProjects, rows.Err()
}

func parseOpenCodeCurrentSkillPartsToSink(db *sql.DB, messageRows *openCodeCurrentMessageRowSet, defaultSource string, sessionOverrides map[string]bool, emitEntry func(TokenEntry) error) error {
	hasSessionPath := openCodeColumnExists(db, "session", "path")
	hasSessionModel := openCodeColumnExists(db, "session", "model")

	selectCols := `
		COALESCE(p.id, ''),
		COALESCE(p.session_id, ''),
		COALESCE(p.time_created, 0),
		COALESCE(json_extract(p.data, '$.state.input.name'), json_extract(p.data, '$.input.name'), ''),
		COALESCE(m.data, '{}'),
		COALESCE(s.directory, '')`
	if hasSessionPath {
		selectCols += `,
		COALESCE(s.path, '')`
	}
	if hasSessionModel {
		selectCols += `,
		COALESCE(s.model, '')`
	}

	rows, err := db.Query(`SELECT ` + selectCols + `
		FROM part p
		` + messageRows.joinOnMessageID("m", "p") + `
		LEFT JOIN session s ON s.id = p.session_id
		WHERE json_extract(p.data, '$.tool') = 'skill'
		ORDER BY p.time_created, p.id
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var partID, sessionID, skillName, messageJSON, sessionDirectory, sessionPath, sessionModelJSON string
		var rowCreatedAt int64
		scanArgs := []interface{}{&partID, &sessionID, &rowCreatedAt, &skillName, &messageJSON, &sessionDirectory}
		if hasSessionPath {
			scanArgs = append(scanArgs, &sessionPath)
		}
		if hasSessionModel {
			scanArgs = append(scanArgs, &sessionModelJSON)
		}
		if rows.Scan(scanArgs...) != nil {
			continue
		}

		skill := normalizeSkillName(skillName)
		if skill == "" {
			continue
		}

		var msg openCodeMessageData
		if json.Unmarshal([]byte(messageJSON), &msg) != nil {
			msg = openCodeMessageData{}
		}

		createdAt := rowCreatedAt
		if createdAt == 0 {
			createdAt = msg.Time.Created
		}
		if createdAt == 0 {
			continue
		}

		project := openCodeProjectName(msg.Path.Root, msg.Path.CWD, sessionPath, sessionDirectory)

		model := msg.ModelID
		if model == "" {
			model = openCodeSessionModelID(sessionModelJSON)
		}
		if model == "" {
			model = "unknown"
		}

		source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
		counts := map[string]int{skill: 1}
		dedupKey := ""
		if partID != "" {
			dedupKey = source + ":skill:" + partID
		}
		if err := emitEntry(TokenEntry{
			Source:      source,
			Model:       model,
			Project:     project,
			Skills:      skillNames(counts),
			SkillCounts: counts,
			Timestamp:   openCodeUnixTime(createdAt),
			DedupKey:    dedupKey,
		}); err != nil {
			return err
		}
	}
	return rows.Err()
}

func parseOpenCodeCurrentSessionAggregates(db *sql.DB, detailTokenSessions, sessionHasEvents map[string]bool, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, []SessionEvent, map[string]string, error) {
	// tokens_* columns only exist in newer OpenCode schemas that pre-aggregate
	// token usage at the session level. If they are missing, skip this step
	// entirely — token data will come from message/part parsing instead.
	if !openCodeColumnExists(db, "session", "tokens_input") {
		// Fall back: emit session-level events for sessions we haven't seen yet
		// so that session counts remain accurate even without token aggregates.
		return parseOpenCodeSessionEventsOnly(db, sessionHasEvents, defaultSource, sessionOverrides)
	}

	hasPath := openCodeColumnExists(db, "session", "path")
	hasModel := openCodeColumnExists(db, "session", "model")

	selectCols := `COALESCE(id, ''), COALESCE(directory, '')`
	if hasPath {
		selectCols += `, COALESCE(path, '')`
	}
	if hasModel {
		selectCols += `, COALESCE(model, '')`
	}
	selectCols += `,
		COALESCE(time_created, 0),
		COALESCE(time_updated, 0),
		COALESCE(tokens_input, 0),
		COALESCE(tokens_output, 0),
		COALESCE(tokens_reasoning, 0),
		COALESCE(tokens_cache_read, 0),
		COALESCE(tokens_cache_write, 0)`

	rows, err := db.Query(`SELECT ` + selectCols + `
		FROM session
		WHERE COALESCE(tokens_input, 0) + COALESCE(tokens_output, 0) +
			COALESCE(tokens_reasoning, 0) + COALESCE(tokens_cache_read, 0) +
			COALESCE(tokens_cache_write, 0) > 0
		ORDER BY time_created, id
	`)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()

	var entries []TokenEntry
	var events []SessionEvent
	sessionProjects := make(map[string]string)

	for rows.Next() {
		var sessionID, sessionDirectory, sessionPath, sessionModelJSON string
		var createdAt, updatedAt int64
		var tokens openCodeTokens
		scanArgs := []interface{}{&sessionID, &sessionDirectory}
		if hasPath {
			scanArgs = append(scanArgs, &sessionPath)
		}
		if hasModel {
			scanArgs = append(scanArgs, &sessionModelJSON)
		}
		scanArgs = append(scanArgs, &createdAt, &updatedAt,
			&tokens.Input, &tokens.Output, &tokens.Reasoning,
			&tokens.Cache.Read, &tokens.Cache.Write)
		if rows.Scan(scanArgs...) != nil {
			continue
		}

		project := openCodeProjectName(sessionPath, sessionDirectory)
		if project != "unknown" {
			sessionProjects[sessionID] = project
		}

		source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
		if !detailTokenSessions[sessionID] {
			model := openCodeSessionModelID(sessionModelJSON)
			if model == "" {
				model = "unknown"
			}
			if entry, ok := openCodeTokenEntry(source, tokens, model, project, openCodeSessionTokenTime(createdAt, updatedAt), "session:"+sessionID); ok {
				entries = append(entries, entry)
			}
		}

		if !sessionHasEvents[sessionID] {
			events = append(events, openCodeSessionAggregateEvents(source, sessionID, project, createdAt, updatedAt)...)
		}
	}

	return entries, events, sessionProjects, rows.Err()
}

func parseOpenCodeCurrentSessionAggregatesToSink(db *sql.DB, sessionState *openCodeSessionStateIndex, defaultSource string, sessionOverrides map[string]bool, emitEntry func(TokenEntry) error, emitEvent func(SessionEvent) error) error {
	if !openCodeColumnExists(db, "session", "tokens_input") {
		return parseOpenCodeSessionEventsOnlyToSink(db, sessionState, defaultSource, sessionOverrides, emitEvent)
	}

	hasPath := openCodeColumnExists(db, "session", "path")
	hasModel := openCodeColumnExists(db, "session", "model")

	selectCols := `COALESCE(id, ''), COALESCE(directory, '')`
	if hasPath {
		selectCols += `, COALESCE(path, '')`
	}
	if hasModel {
		selectCols += `, COALESCE(model, '')`
	}
	selectCols += `,
		COALESCE(time_created, 0),
		COALESCE(time_updated, 0),
		COALESCE(tokens_input, 0),
		COALESCE(tokens_output, 0),
		COALESCE(tokens_reasoning, 0),
		COALESCE(tokens_cache_read, 0),
		COALESCE(tokens_cache_write, 0)`

	rows, err := db.Query(`SELECT ` + selectCols + `
		FROM session
		WHERE COALESCE(tokens_input, 0) + COALESCE(tokens_output, 0) +
			COALESCE(tokens_reasoning, 0) + COALESCE(tokens_cache_read, 0) +
			COALESCE(tokens_cache_write, 0) > 0
		ORDER BY time_created, id
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var sessionID, sessionDirectory, sessionPath, sessionModelJSON string
		var createdAt, updatedAt int64
		var tokens openCodeTokens
		scanArgs := []interface{}{&sessionID, &sessionDirectory}
		if hasPath {
			scanArgs = append(scanArgs, &sessionPath)
		}
		if hasModel {
			scanArgs = append(scanArgs, &sessionModelJSON)
		}
		scanArgs = append(scanArgs, &createdAt, &updatedAt,
			&tokens.Input, &tokens.Output, &tokens.Reasoning,
			&tokens.Cache.Read, &tokens.Cache.Write)
		if rows.Scan(scanArgs...) != nil {
			continue
		}

		project := openCodeProjectName(sessionPath, sessionDirectory)

		source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
		if !sessionState.sessionHasDetailTokens(sessionID) {
			model := openCodeSessionModelID(sessionModelJSON)
			if model == "" {
				model = "unknown"
			}
			if entry, ok := openCodeTokenEntry(source, tokens, model, project, openCodeSessionTokenTime(createdAt, updatedAt), "session:"+sessionID); ok {
				if err := emitEntry(entry); err != nil {
					return err
				}
			}
		}

		if !sessionState.sessionHasEvents(sessionID) {
			for _, event := range openCodeSessionAggregateEvents(source, sessionID, project, createdAt, updatedAt) {
				if err := emitEvent(event); err != nil {
					return err
				}
			}
		}
	}
	return rows.Err()
}

// parseOpenCodeSessionEventsOnly emits session-level events for schemas that
// lack tokens_* columns, ensuring session/message counts remain accurate.
func parseOpenCodeSessionEventsOnly(db *sql.DB, sessionHasEvents map[string]bool, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, []SessionEvent, map[string]string, error) {
	rows, err := db.Query(`
		SELECT COALESCE(id, ''), COALESCE(directory, ''),
			COALESCE(time_created, 0), COALESCE(time_updated, 0)
		FROM session
		ORDER BY time_created, id
	`)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()

	var events []SessionEvent
	sessionProjects := make(map[string]string)

	for rows.Next() {
		var sessionID, sessionDirectory string
		var createdAt, updatedAt int64
		if rows.Scan(&sessionID, &sessionDirectory, &createdAt, &updatedAt) != nil {
			continue
		}

		project := openCodeProjectName(sessionDirectory)
		if project != "unknown" {
			sessionProjects[sessionID] = project
		}

		if !sessionHasEvents[sessionID] {
			source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
			events = append(events, openCodeSessionAggregateEvents(source, sessionID, project, createdAt, updatedAt)...)
		}
	}

	return nil, events, sessionProjects, rows.Err()
}

func parseOpenCodeSessionEventsOnlyToSink(db *sql.DB, sessionState *openCodeSessionStateIndex, defaultSource string, sessionOverrides map[string]bool, emitEvent func(SessionEvent) error) error {
	rows, err := db.Query(`
		SELECT COALESCE(id, ''), COALESCE(directory, ''),
			COALESCE(time_created, 0), COALESCE(time_updated, 0)
		FROM session
		ORDER BY time_created, id
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var sessionID, sessionDirectory string
		var createdAt, updatedAt int64
		if rows.Scan(&sessionID, &sessionDirectory, &createdAt, &updatedAt) != nil {
			continue
		}

		project := openCodeProjectName(sessionDirectory)

		if !sessionState.sessionHasEvents(sessionID) {
			source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
			for _, event := range openCodeSessionAggregateEvents(source, sessionID, project, createdAt, updatedAt) {
				if err := emitEvent(event); err != nil {
					return err
				}
			}
		}
	}

	return rows.Err()
}

func parseOpenCodeLegacyDB(db *sql.DB, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, []SessionEvent, error) {
	// Legacy OpenCode stores messages with token usage in a messages table.
	// Schema: id, session_id, role, model_id, provider_id, tokens JSON, created_at.
	rows, err := db.Query(`
		SELECT
			COALESCE(id, ''),
			COALESCE(session_id, ''),
			COALESCE(role, ''),
			COALESCE(model_id, ''),
			COALESCE(tokens, '{}'),
			COALESCE(created_at, 0)
		FROM messages
		WHERE role = 'assistant' AND tokens IS NOT NULL AND tokens != '{}'
	`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var entries []TokenEntry
	var events []SessionEvent

	for rows.Next() {
		var messageID, sessionID, role, modelID, tokensJSON string
		var createdAt int64

		if rows.Scan(&messageID, &sessionID, &role, &modelID, &tokensJSON, &createdAt) != nil {
			continue
		}

		if createdAt == 0 || modelID == "" {
			continue
		}

		ts := openCodeUnixTime(createdAt)
		var tokens openCodeTokens
		if json.Unmarshal([]byte(tokensJSON), &tokens) != nil {
			continue
		}

		source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
		events = append(events, SessionEvent{
			SessionID: sessionID,
			Source:    source,
			Project:   "unknown",
			Timestamp: ts,
			Role:      role,
		})

		if entry, ok := openCodeTokenEntry(source, tokens, modelID, "unknown", ts, messageID); ok {
			entries = append(entries, entry)
		}
	}

	// Also get user messages for session tracking
	userRows, err := db.Query(`
		SELECT COALESCE(session_id, ''), COALESCE(created_at, 0)
		FROM messages WHERE role = 'user' AND created_at > 0
	`)
	if err == nil {
		defer userRows.Close()
		for userRows.Next() {
			var sessionID string
			var createdAt int64
			if userRows.Scan(&sessionID, &createdAt) != nil {
				continue
			}
			source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
			events = append(events, SessionEvent{
				SessionID: sessionID,
				Source:    source,
				Project:   "unknown",
				Timestamp: openCodeUnixTime(createdAt),
				Role:      "user",
			})
		}
	}

	return entries, events, rows.Err()
}

func parseOpenCodeLegacyDBToSink(db *sql.DB, defaultSource string, sessionOverrides map[string]bool, sink fullReportFileSink, normalize func(TokenEntry) TokenEntry) (int, error) {
	rows, err := db.Query(`
		SELECT
			COALESCE(id, ''),
			COALESCE(session_id, ''),
			COALESCE(role, ''),
			COALESCE(model_id, ''),
			COALESCE(tokens, '{}'),
			COALESCE(created_at, 0)
		FROM messages
		WHERE role = 'assistant' AND tokens IS NOT NULL AND tokens != '{}'
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var messageID, sessionID, role, modelID, tokensJSON string
		var createdAt int64

		if rows.Scan(&messageID, &sessionID, &role, &modelID, &tokensJSON, &createdAt) != nil {
			continue
		}
		if createdAt == 0 || modelID == "" {
			continue
		}

		ts := openCodeUnixTime(createdAt)
		var tokens openCodeTokens
		if json.Unmarshal([]byte(tokensJSON), &tokens) != nil {
			continue
		}

		source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
		if err := sink.AddEvent(SessionEvent{
			SessionID: sessionID,
			Source:    source,
			Project:   "unknown",
			Timestamp: ts,
			Role:      role,
		}); err != nil {
			return count, err
		}
		count++

		if entry, ok := openCodeTokenEntry(source, tokens, modelID, "unknown", ts, messageID); ok {
			if normalize != nil {
				entry = normalize(entry)
			}
			if err := sink.AddEntry(entry); err != nil {
				return count, err
			}
			count++
		}
	}
	if err := rows.Err(); err != nil {
		return count, err
	}

	userRows, err := db.Query(`
		SELECT COALESCE(session_id, ''), COALESCE(created_at, 0)
		FROM messages WHERE role = 'user' AND created_at > 0
	`)
	if err == nil {
		defer userRows.Close()
		for userRows.Next() {
			var sessionID string
			var createdAt int64
			if userRows.Scan(&sessionID, &createdAt) != nil {
				continue
			}
			source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
			if err := sink.AddEvent(SessionEvent{
				SessionID: sessionID,
				Source:    source,
				Project:   "unknown",
				Timestamp: openCodeUnixTime(createdAt),
				Role:      "user",
			}); err != nil {
				return count, err
			}
			count++
		}
		if err := userRows.Err(); err != nil {
			return count, err
		}
	}

	return count, nil
}

func parseOpenCodeMessageFileWithSource(fp, sessionID, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, []SessionEvent) {
	data, err := os.ReadFile(fp)
	if err != nil {
		return nil, nil
	}

	var msg openCodeLegacyMessage

	if json.Unmarshal(data, &msg) != nil {
		return nil, nil
	}

	return openCodeLegacyMessageRecords(msg, sessionID, defaultSource, sessionOverrides)
}

func parseOpenCodeMessageFileWithSourceToSink(fp, sessionID, defaultSource string, sessionOverrides map[string]bool, sink fullReportFileSink) error {
	f, err := openFullReportLegacyJSONFile(fp, defaultSource)
	if err != nil {
		return err
	}
	defer f.Close()

	msg, err := decodeOpenCodeLegacyMessage(json.NewDecoder(f))
	if err != nil {
		return err
	}
	entries, events := openCodeLegacyMessageRecords(msg, sessionID, defaultSource, sessionOverrides)
	return stageParseResultToFullReportStore(sink, &ParseResult{Entries: entries, Events: events}, defaultSource)
}

type openCodeLegacyMessage struct {
	ID         string          `json:"id"`
	Role       string          `json:"role"`
	ModelID    string          `json:"modelID"`
	ProviderID string          `json:"providerID"`
	Tokens     *openCodeTokens `json:"tokens"`
	Time       struct {
		Created int64 `json:"created"`
	} `json:"time"`
	Path struct {
		CWD  string `json:"cwd"`
		Root string `json:"root"`
	} `json:"path"`
}

func decodeOpenCodeLegacyMessage(decoder *json.Decoder) (openCodeLegacyMessage, error) {
	var msg openCodeLegacyMessage
	if err := decodeJSONObjectFieldsStrict(decoder, map[string]func(*json.Decoder) error{
		"id":         func(dec *json.Decoder) error { return dec.Decode(&msg.ID) },
		"role":       func(dec *json.Decoder) error { return dec.Decode(&msg.Role) },
		"modelID":    func(dec *json.Decoder) error { return dec.Decode(&msg.ModelID) },
		"providerID": func(dec *json.Decoder) error { return dec.Decode(&msg.ProviderID) },
		"tokens":     func(dec *json.Decoder) error { return dec.Decode(&msg.Tokens) },
		"time": func(dec *json.Decoder) error {
			return dec.Decode(&msg.Time)
		},
		"path": func(dec *json.Decoder) error {
			return dec.Decode(&msg.Path)
		},
	}); err != nil {
		return msg, err
	}
	return msg, nil
}

func openCodeLegacyMessageRecords(msg openCodeLegacyMessage, sessionID, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, []SessionEvent) {
	if msg.Time.Created == 0 {
		return nil, nil
	}

	ts := openCodeUnixTime(msg.Time.Created)
	project := openCodeProjectName(msg.Path.Root, msg.Path.CWD)
	source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)

	role := "assistant"
	if msg.Role == "user" {
		role = "user"
	}

	events := []SessionEvent{{
		SessionID: sessionID,
		Source:    source,
		Project:   project,
		Timestamp: ts,
		Role:      role,
	}}

	if msg.Tokens == nil || role != "assistant" {
		return nil, events
	}

	model := msg.ModelID
	if model == "" {
		model = "unknown"
	}

	entry, ok := openCodeTokenEntry(source, *msg.Tokens, model, project, ts, msg.ID)
	if !ok {
		return nil, events
	}

	return []TokenEntry{entry}, events
}

func openCodeTokenEntry(source string, tokens openCodeTokens, model, project string, ts time.Time, messageID string) (TokenEntry, bool) {
	if source == "" {
		source = openCodeSource
	}
	entry := TokenEntry{
		Source:                   source,
		Model:                    model,
		Project:                  project,
		Timestamp:                ts,
		InputTokens:              max(0, tokens.Input),
		OutputTokens:             max(0, tokens.Output),
		CachedInputTokens:        max(0, tokens.Cache.Read),
		CacheCreationInputTokens: max(0, tokens.Cache.Write),
		ReasoningOutputTokens:    max(0, tokens.Reasoning),
	}
	if messageID != "" {
		entry.DedupKey = source + ":" + messageID
	}
	total := entry.InputTokens + entry.OutputTokens + entry.CachedInputTokens + entry.CacheCreationInputTokens + entry.ReasoningOutputTokens
	return entry, total > 0
}

func openCodeProjectName(paths ...string) string {
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		cleaned := filepath.Clean(p)
		if cleaned == "." || cleaned == string(filepath.Separator) {
			continue
		}
		if base := filepath.Base(cleaned); base != "" && base != "." && base != string(filepath.Separator) {
			return base
		}
	}
	return "unknown"
}

func openCodeSessionModelID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var model struct {
		ID string `json:"id"`
	}
	if json.Unmarshal([]byte(raw), &model) != nil {
		return raw
	}
	return strings.TrimSpace(model.ID)
}

func openCodeSessionTokenTime(createdAt, updatedAt int64) time.Time {
	if updatedAt > 0 {
		return openCodeUnixTime(updatedAt)
	}
	return openCodeUnixTime(createdAt)
}

func openCodeSessionAggregateEvents(source, sessionID, project string, createdAt, updatedAt int64) []SessionEvent {
	if source == "" {
		source = openCodeSource
	}
	if createdAt == 0 && updatedAt == 0 {
		return nil
	}
	if createdAt == 0 {
		createdAt = updatedAt
	}
	if updatedAt == 0 {
		updatedAt = createdAt
	}

	events := []SessionEvent{{
		SessionID: sessionID,
		Source:    source,
		Project:   project,
		Timestamp: openCodeUnixTime(createdAt),
		Role:      "user",
		Synthetic: true,
	}}
	if updatedAt != createdAt {
		events = append(events, SessionEvent{
			SessionID: sessionID,
			Source:    source,
			Project:   project,
			Timestamp: openCodeUnixTime(updatedAt),
			Role:      "assistant",
		})
	}
	return events
}

func openCodeColumnExists(db *sql.DB, table, column string) bool {
	validTables := map[string]bool{"session": true, "message": true, "part": true, "tool_result": true}
	if !validTables[table] {
		return false
	}
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, dtype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if rows.Scan(&cid, &name, &dtype, &notnull, &dflt, &pk) != nil {
			continue
		}
		if name == column {
			return true
		}
	}
	return false
}

func openCodeIsMissingSQLiteSchemaError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table") || strings.Contains(msg, "no such column")
}

func openCodeUnixTime(value int64) time.Time {
	if value > 1e12 {
		return time.UnixMilli(value).UTC()
	}
	return time.Unix(value, 0).UTC()
}
