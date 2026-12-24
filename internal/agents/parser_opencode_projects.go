package agents

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

const (
	openCodeCurrentMessageFirstRowsTable      = "decade_opencode_current_message_first_rows"
	openCodeCurrentMessageFirstRowsIDIndex    = "decade_opencode_current_message_first_rows_id_idx"
	openCodeCurrentMessageFirstRowsOrderIndex = "decade_opencode_current_message_first_rows_order_idx"
)

type openCodeCurrentMessageRowSet struct {
	table         string
	direct        bool
	directOrderBy string
	joinBySession bool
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
	if r == nil || r.direct {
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
	defer func() { _ = rows.Close() }()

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
