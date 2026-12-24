package agents

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

func readOpenCodeDB(dbPath, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, []SessionEvent, error) {
	db, err := sql.Open(sqliteDriver, dbPath+"?mode=ro")
	if err != nil {
		return nil, nil, err
	}
	db.SetMaxOpenConns(1)
	defer func() { _ = db.Close() }()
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
	defer func() { _ = rows.Close() }()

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
	defer func() { _ = rows.Close() }()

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
	defer func() { _ = rows.Close() }()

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
	defer func() { _ = rows.Close() }()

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
	defer func() { _ = rows.Close() }()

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
