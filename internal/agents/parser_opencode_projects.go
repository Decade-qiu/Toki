package agents

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	defaultOpenCodeMaxFileSessions            int64 = 100_000
	defaultOpenCodeMaxSessionStateBytes       int64 = 32 * 1024 * 1024
	openCodeSessionStateEntryOverhead         int64 = 64
	openCodeCurrentMessageFirstRowsTable            = "decade_opencode_current_message_first_rows"
	openCodeCurrentMessageFirstRowsIDIndex          = "decade_opencode_current_message_first_rows_id_idx"
	openCodeCurrentMessageFirstRowsOrderIndex       = "decade_opencode_current_message_first_rows_order_idx"

	// Higher priorities mirror the buffered parser's final event backfill order.
	openCodeProjectPrioritySkill            = 10
	openCodeProjectPrioritySessionAggregate = 20
	openCodeProjectPriorityMessageFallback  = 30
	openCodeProjectPriorityMessagePath      = 40
	openCodeProjectPriorityPart             = 50
)

type openCodeSessionState struct {
	project         string
	projectPriority int
	hasEvents       bool
	hasDetailTokens bool
}

type openCodeCurrentMessageRowSet struct {
	table         string
	direct        bool
	directOrderBy string
	joinBySession bool
}

type openCodeSessionStateIndex struct {
	source        string
	sessions      map[string]openCodeSessionState
	usedBytes     int64
	maxSessions   int64
	maxStateBytes int64
}

func newOpenCodeSessionStateIndex(source string) *openCodeSessionStateIndex {
	return &openCodeSessionStateIndex{
		source:        source,
		sessions:      make(map[string]openCodeSessionState),
		maxSessions:   fullReportIntEnv("DECADE_COLLECTOR_OPENCODE_MAX_SESSION_PROJECTS", defaultOpenCodeMaxFileSessions, 1, 10_000_000),
		maxStateBytes: fullReportIntEnv("DECADE_COLLECTOR_OPENCODE_MAX_PROJECT_MAP_BYTES", defaultOpenCodeMaxSessionStateBytes, 1, 1<<40),
	}
}

func (r *openCodeSessionStateIndex) set(sessionID, project string, priority int, overwriteSamePriority bool) error {
	if project == "" || project == "unknown" {
		return nil
	}
	current, exists := r.sessions[sessionID]
	if exists && (priority < current.projectPriority || (priority == current.projectPriority && !overwriteSamePriority)) {
		return nil
	}

	projectBytes := int64(len(project))
	projectedBytes := r.usedBytes
	if exists {
		projectedBytes += projectBytes - int64(len(current.project))
	} else {
		if int64(len(r.sessions))+1 > r.maxSessions {
			return r.sessionCountCapacityError()
		}
		projectedBytes += int64(len(sessionID)) + projectBytes + openCodeSessionStateEntryOverhead
	}
	if projectedBytes > r.maxStateBytes {
		return r.sessionBytesCapacityError()
	}

	if !exists {
		sessionID = strings.Clone(sessionID)
	}
	current.project = strings.Clone(project)
	current.projectPriority = priority
	r.sessions[sessionID] = current
	r.usedBytes = projectedBytes
	return nil
}

func (r *openCodeSessionStateIndex) markEvent(sessionID string) error {
	key, state, err := r.ensure(sessionID)
	if err != nil {
		return err
	}
	state.hasEvents = true
	r.sessions[key] = state
	return nil
}

func (r *openCodeSessionStateIndex) markDetailTokens(sessionID string) error {
	key, state, err := r.ensure(sessionID)
	if err != nil {
		return err
	}
	state.hasDetailTokens = true
	r.sessions[key] = state
	return nil
}

func (r *openCodeSessionStateIndex) ensure(sessionID string) (string, openCodeSessionState, error) {
	if state, ok := r.sessions[sessionID]; ok {
		return sessionID, state, nil
	}
	if int64(len(r.sessions))+1 > r.maxSessions {
		return "", openCodeSessionState{}, r.sessionCountCapacityError()
	}
	projectedBytes := r.usedBytes + int64(len(sessionID)) + openCodeSessionStateEntryOverhead
	if projectedBytes > r.maxStateBytes {
		return "", openCodeSessionState{}, r.sessionBytesCapacityError()
	}
	key := strings.Clone(sessionID)
	r.sessions[key] = openCodeSessionState{}
	r.usedBytes = projectedBytes
	return key, openCodeSessionState{}, nil
}

func (r *openCodeSessionStateIndex) sessionCountCapacityError() error {
	return fmt.Errorf("%w: %s current-schema full-report session state exceeded %d sessions; rerun with DECADE_COLLECTOR_OPENCODE_MAX_SESSION_PROJECTS=<count> after confirming memory headroom",
		errFullReportCapacity, r.source, r.maxSessions)
}

func (r *openCodeSessionStateIndex) sessionBytesCapacityError() error {
	return fmt.Errorf("%w: %s current-schema full-report session state exceeded %s; rerun with DECADE_COLLECTOR_OPENCODE_MAX_PROJECT_MAP_BYTES=<bytes> after confirming memory headroom",
		errFullReportCapacity, r.source, formatBytes(r.maxStateBytes))
}

func (r *openCodeSessionStateIndex) resolve(sessionID, fallback string) string {
	if candidate, ok := r.sessions[sessionID]; ok && candidate.project != "" {
		return candidate.project
	}
	return fallback
}

func (r *openCodeSessionStateIndex) sessionHasEvents(sessionID string) bool {
	return r.sessions[sessionID].hasEvents
}

func (r *openCodeSessionStateIndex) sessionHasDetailTokens(sessionID string) bool {
	return r.sessions[sessionID].hasDetailTokens
}

func prepareOpenCodeCurrentMessageRows(db *sql.DB) (*openCodeCurrentMessageRowSet, error) {
	if _, err := db.Exec(`DROP TABLE IF EXISTS temp.` + openCodeCurrentMessageFirstRowsTable); err != nil {
		return nil, err
	}

	rowIDExpr, rowIDOrderExpr, err := openCodeCurrentMessageRowIDExpressions(db)
	if err != nil {
		return nil, err
	}
	primaryKey := openCodeMessagePrimaryKey(db)
	if primaryKey.isSingleID() {
		return &openCodeCurrentMessageRowSet{
			table:         `message`,
			direct:        true,
			directOrderBy: openCodeQualifyMessageOrderExpr(rowIDOrderExpr, "m"),
		}, nil
	}

	partitionBy := `COALESCE(id, '')`
	joinBySession := false
	if primaryKey.isIDSessionID() {
		partitionBy = `COALESCE(id, ''), COALESCE(session_id, '')`
		joinBySession = true
	}

	if _, err := db.Exec(`CREATE TEMP TABLE ` + openCodeCurrentMessageFirstRowsTable + ` AS ` +
		openCodeCurrentMessageFirstRowsSelectSQL(rowIDExpr, rowIDOrderExpr, partitionBy)); err != nil {
		return nil, err
	}
	if _, err := db.Exec(`CREATE INDEX temp.` + openCodeCurrentMessageFirstRowsIDIndex + ` ON ` + openCodeCurrentMessageFirstRowsTable + `(id)`); err != nil {
		return nil, err
	}
	if _, err := db.Exec(`CREATE INDEX temp.` + openCodeCurrentMessageFirstRowsOrderIndex + ` ON ` + openCodeCurrentMessageFirstRowsTable + `(time_created, id, message_rowid)`); err != nil {
		return nil, err
	}
	return &openCodeCurrentMessageRowSet{
		table:         `temp.` + openCodeCurrentMessageFirstRowsTable,
		joinBySession: joinBySession,
	}, nil
}

func (r *openCodeCurrentMessageRowSet) close(db *sql.DB) {
	if r == nil {
		return
	}
	if r.direct {
		return
	}
	_, _ = db.Exec(`DROP TABLE IF EXISTS ` + r.table)
}

func (r *openCodeCurrentMessageRowSet) from(alias string) string {
	return r.table + ` ` + alias
}

func (r *openCodeCurrentMessageRowSet) orderBy(alias string) string {
	if r.direct {
		if alias == "m" {
			return alias + `.time_created, ` + alias + `.id, ` + r.directOrderBy
		}
		return alias + `.time_created, ` + alias + `.id`
	}
	return alias + `.time_created, ` + alias + `.id, ` + alias + `.message_rowid`
}

func (r *openCodeCurrentMessageRowSet) joinOnMessageID(alias, partAlias string) string {
	join := `LEFT JOIN ` + r.from(alias) + ` ON COALESCE(` + partAlias + `.message_id, '') != '' AND ` + alias + `.id = ` + partAlias + `.message_id`
	if r.joinBySession {
		join += ` AND ` + alias + `.session_id = ` + partAlias + `.session_id`
	}
	return join
}

func (r *openCodeCurrentMessageRowSet) messageDedupKeyExpr(alias string) string {
	if r.joinBySession {
		return `CASE WHEN COALESCE(` + alias + `.id, '') = '' THEN '' ELSE COALESCE(` + alias + `.id, '') || ':session:' || COALESCE(` + alias + `.session_id, '') END`
	}
	return `COALESCE(` + alias + `.id, '')`
}

func openCodeCurrentMessageRowIDExpressions(db *sql.DB) (valueExpr, orderExpr string, err error) {
	var rowID int64
	err = db.QueryRow(`SELECT rowid FROM message LIMIT 1`).Scan(&rowID)
	if err == nil || errors.Is(err, sql.ErrNoRows) {
		return `rowid`, `rowid`, nil
	}
	if openCodeIsMissingSQLiteRowIDError(err) {
		// WITHOUT ROWID tables cannot contain dirty duplicate primary keys. Keep a
		// synthetic tie column so the shared temp schema remains stable.
		return `0`, `COALESCE(id, '')`, nil
	}
	return "", "", err
}

type openCodeMessagePrimaryKeyColumns []string

func (pk openCodeMessagePrimaryKeyColumns) isSingleID() bool {
	return len(pk) == 1 && strings.EqualFold(pk[0], "id")
}

func (pk openCodeMessagePrimaryKeyColumns) isIDSessionID() bool {
	if len(pk) != 2 {
		return false
	}
	hasID := false
	hasSessionID := false
	for _, column := range pk {
		switch {
		case strings.EqualFold(column, "id"):
			hasID = true
		case strings.EqualFold(column, "session_id"):
			hasSessionID = true
		default:
			return false
		}
	}
	return hasID && hasSessionID
}

func openCodeMessagePrimaryKey(db *sql.DB) openCodeMessagePrimaryKeyColumns {
	rows, err := db.Query(`PRAGMA table_info(message)`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	columnsByPKOrder := map[int]string{}
	for rows.Next() {
		var cid int
		var name, columnType string
		var notNull, pk int
		var defaultValue sql.NullString
		if rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk) != nil {
			continue
		}
		if pk > 0 {
			columnsByPKOrder[pk] = name
		}
	}
	if len(columnsByPKOrder) == 0 {
		return nil
	}
	key := make(openCodeMessagePrimaryKeyColumns, 0, len(columnsByPKOrder))
	for i := 1; i <= len(columnsByPKOrder); i++ {
		column, ok := columnsByPKOrder[i]
		if !ok {
			return nil
		}
		key = append(key, column)
	}
	return key
}

func openCodeCurrentMessageFirstRowsSelectSQL(rowIDExpr, rowIDOrderExpr, partitionBy string) string {
	return fmt.Sprintf(`SELECT message_rowid, id, session_id, time_created, data
		FROM (
			SELECT
				%[1]s AS message_rowid,
				COALESCE(id, '') AS id,
				COALESCE(session_id, '') AS session_id,
				COALESCE(time_created, 0) AS time_created,
				COALESCE(data, '{}') AS data,
				ROW_NUMBER() OVER (
					PARTITION BY %[3]s
					ORDER BY COALESCE(time_created, 0), %[2]s
				) AS decade_row_number
			FROM message
		)
		WHERE id = '' OR decade_row_number = 1`, rowIDExpr, rowIDOrderExpr, partitionBy)
}

func openCodeQualifyMessageOrderExpr(expr, alias string) string {
	switch expr {
	case "rowid":
		return alias + `.rowid`
	case "COALESCE(id, '')":
		return `COALESCE(` + alias + `.id, '')`
	default:
		if strings.Contains(expr, ".") || strings.ContainsAny(expr, " ()") {
			return expr
		}
		return alias + `.` + expr
	}
}

func openCodeIsMissingSQLiteRowIDError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such column: rowid")
}

// collectOpenCodeCurrentSessionState runs before any sink writes and retains
// bounded per-session state, never message IDs or the event stream.
func collectOpenCodeCurrentSessionState(db *sql.DB, source string, messageRows *openCodeCurrentMessageRowSet) (*openCodeSessionStateIndex, error) {
	resolver := newOpenCodeSessionStateIndex(source)
	if err := collectOpenCodeMessageProjects(db, resolver, messageRows); err != nil {
		return nil, err
	}

	for _, scan := range []struct {
		label string
		fn    func(*sql.DB, *openCodeSessionStateIndex) error
	}{
		{label: "current part token project query", fn: func(db *sql.DB, resolver *openCodeSessionStateIndex) error {
			return collectOpenCodePartProjects(db, resolver, messageRows)
		}},
		{label: "current session aggregate project query", fn: collectOpenCodeSessionProjects},
		{label: "current skill project query", fn: func(db *sql.DB, resolver *openCodeSessionStateIndex) error {
			return collectOpenCodeSkillProjects(db, resolver, messageRows)
		}},
	} {
		if err := scan.fn(db, resolver); err != nil {
			if errors.Is(err, errFullReportCapacity) {
				return nil, err
			}
			if !openCodeIsMissingSQLiteSchemaError(err) {
				logf("  %s: %s failed: %v", source, scan.label, err)
			}
		}
	}
	return resolver, nil
}

func collectOpenCodeMessageProjects(db *sql.DB, resolver *openCodeSessionStateIndex, messageRows *openCodeCurrentMessageRowSet) error {
	hasSessionPath := openCodeColumnExists(db, "session", "path")
	selectCols := `
		COALESCE(m.id, ''),
		COALESCE(m.session_id, ''),
		COALESCE(m.time_created, 0),
		COALESCE(m.data, '{}'),
		COALESCE(s.directory, '')`
	if hasSessionPath {
		selectCols += `,
		COALESCE(s.path, '')`
	}
	rows, err := db.Query(`SELECT ` + selectCols + `
		FROM ` + messageRows.from("m") + `
		LEFT JOIN session s ON s.id = m.session_id
		ORDER BY ` + messageRows.orderBy("m") + `
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var messageID, sessionID, dataJSON, sessionDirectory, sessionPath string
		var rowCreatedAt int64
		scanArgs := []interface{}{&messageID, &sessionID, &rowCreatedAt, &dataJSON, &sessionDirectory}
		if hasSessionPath {
			scanArgs = append(scanArgs, &sessionPath)
		}
		if rows.Scan(scanArgs...) != nil {
			continue
		}

		var msg openCodeMessageData
		if json.Unmarshal([]byte(dataJSON), &msg) != nil || (msg.Role != "user" && msg.Role != "assistant") {
			continue
		}
		createdAt := msg.Time.Created
		if createdAt == 0 {
			createdAt = rowCreatedAt
		}
		if createdAt == 0 {
			continue
		}
		if err := resolver.markEvent(sessionID); err != nil {
			return err
		}
		if openCodeMessageHasDetailTokens(msg, rowCreatedAt) {
			if err := resolver.markDetailTokens(sessionID); err != nil {
				return err
			}
		}

		project := openCodeProjectName(msg.Path.Root, msg.Path.CWD)
		if project != "unknown" {
			if err := resolver.set(sessionID, project, openCodeProjectPriorityMessagePath, true); err != nil {
				return err
			}
			continue
		}
		project = openCodeProjectName(sessionPath, sessionDirectory)
		if err := resolver.set(sessionID, project, openCodeProjectPriorityMessageFallback, false); err != nil {
			return err
		}
	}
	return rows.Err()
}

func collectOpenCodePartProjects(db *sql.DB, resolver *openCodeSessionStateIndex, messageRows *openCodeCurrentMessageRowSet) error {
	hasSessionPath := openCodeColumnExists(db, "session", "path")
	selectCols := `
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
		var messageID, sessionID, partJSON, messageJSON, sessionDirectory, sessionPath string
		var partCreatedAt, messageCreatedAt int64
		scanArgs := []interface{}{&messageID, &sessionID, &partCreatedAt, &partJSON, &messageCreatedAt, &messageJSON, &sessionDirectory}
		if hasSessionPath {
			scanArgs = append(scanArgs, &sessionPath)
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
			createdAt = partCreatedAt
		}
		if createdAt == 0 {
			continue
		}

		project := openCodeProjectName(part.Path.Root, part.Path.CWD, msg.Path.Root, msg.Path.CWD, sessionPath, sessionDirectory)
		if err := resolver.set(sessionID, project, openCodeProjectPriorityPart, true); err != nil {
			return err
		}
		if openCodeTokensHaveUsage(*part.Tokens) {
			if err := resolver.markDetailTokens(sessionID); err != nil {
				return err
			}
		}
	}
	return rows.Err()
}

func openCodeMessageHasDetailTokens(msg openCodeMessageData, rowCreatedAt int64) bool {
	if msg.Role != "assistant" || msg.Tokens == nil {
		return false
	}
	createdAt := msg.Time.Created
	if createdAt == 0 {
		createdAt = rowCreatedAt
	}
	if createdAt == 0 {
		return false
	}
	return openCodeTokensHaveUsage(*msg.Tokens)
}

func openCodeTokensHaveUsage(tokens openCodeTokens) bool {
	input := max(0, tokens.Input) + max(0, tokens.Cache.Write)
	total := input + max(0, tokens.Output) + max(0, tokens.Cache.Read) + max(0, tokens.Reasoning)
	return total > 0
}

func collectOpenCodeSessionProjects(db *sql.DB, resolver *openCodeSessionStateIndex) error {
	if !openCodeColumnExists(db, "session", "tokens_input") {
		rows, err := db.Query(`
			SELECT COALESCE(id, ''), COALESCE(directory, '')
			FROM session
			ORDER BY time_created, id
		`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var sessionID, sessionDirectory string
			if rows.Scan(&sessionID, &sessionDirectory) != nil {
				continue
			}
			if err := resolver.set(sessionID, openCodeProjectName(sessionDirectory), openCodeProjectPrioritySessionAggregate, false); err != nil {
				return err
			}
		}
		return rows.Err()
	}

	hasSessionPath := openCodeColumnExists(db, "session", "path")
	selectCols := `COALESCE(id, ''), COALESCE(directory, '')`
	if hasSessionPath {
		selectCols += `, COALESCE(path, '')`
	}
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
		var sessionID, sessionDirectory, sessionPath string
		scanArgs := []interface{}{&sessionID, &sessionDirectory}
		if hasSessionPath {
			scanArgs = append(scanArgs, &sessionPath)
		}
		if rows.Scan(scanArgs...) != nil {
			continue
		}
		if err := resolver.set(sessionID, openCodeProjectName(sessionPath, sessionDirectory), openCodeProjectPrioritySessionAggregate, false); err != nil {
			return err
		}
	}
	return rows.Err()
}

func collectOpenCodeSkillProjects(db *sql.DB, resolver *openCodeSessionStateIndex, messageRows *openCodeCurrentMessageRowSet) error {
	hasSessionPath := openCodeColumnExists(db, "session", "path")
	selectCols := `
		COALESCE(p.session_id, ''),
		COALESCE(p.time_created, 0),
		COALESCE(json_extract(p.data, '$.state.input.name'), json_extract(p.data, '$.input.name'), ''),
		COALESCE(m.data, '{}'),
		COALESCE(s.directory, '')`
	if hasSessionPath {
		selectCols += `,
		COALESCE(s.path, '')`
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
		var sessionID, skillName, messageJSON, sessionDirectory, sessionPath string
		var rowCreatedAt int64
		scanArgs := []interface{}{&sessionID, &rowCreatedAt, &skillName, &messageJSON, &sessionDirectory}
		if hasSessionPath {
			scanArgs = append(scanArgs, &sessionPath)
		}
		if rows.Scan(scanArgs...) != nil || normalizeSkillName(skillName) == "" {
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
		if err := resolver.set(sessionID, project, openCodeProjectPrioritySkill, true); err != nil {
			return err
		}
	}
	return rows.Err()
}
