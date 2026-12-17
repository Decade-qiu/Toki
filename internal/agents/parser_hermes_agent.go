package agents

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"time"
)

// hermes-agent records each session in the sessions table of a SQLite file at
// ~/.hermes/state.db, with the individual messages in a messages table. The
// sessions become token entries and the messages become session events, so
// both map onto the existing TokenEntry and SessionEvent shapes.

// defaultHermesAgentDBPaths returns candidate paths for the hermes-agent SQLite DB.
func defaultHermesAgentDBPaths() []string {
	home, _ := os.UserHomeDir()
	return []string{
		filepath.Join(home, ".hermes", "state.db"),
	}
}

// resolveHermesAgentDB returns the first existing DB path, checking env vars first.
// HERMES_STATE_DB is also honoured so an existing personal-automation setup
// keeps working without a second configuration.
func resolveHermesAgentDB() string {
	for _, env := range []string{"DECADE_COLLECTOR_HERMES_DB", "HERMES_STATE_DB"} {
		if p := os.Getenv(env); p != "" {
			if fileExists(p) {
				return p
			}
		}
	}
	for _, p := range defaultHermesAgentDBPaths() {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func ParseHermesAgentWithOptions(opts scanOptions) (*ParseResult, error) {
	dbPath := resolveHermesAgentDB()
	if dbPath == "" {
		return &ParseResult{}, nil
	}
	if opts.FullReportStore != nil && opts.FullScan {
		files := []scanFile{{
			Path: dbPath,
			Parse: func() (*ParseResult, error) {
				return parseHermesAgentDB(dbPath)
			},
			ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
				return nil, parseHermesAgentDBToSink(dbPath, sink)
			},
		}}
		return parseSourceFilesToFullReportStore("hermes-agent", files, opts)
	}

	return parseHermesAgentDB(dbPath)
}

func parseHermesAgentDB(dbPath string) (*ParseResult, error) {
	db, err := sql.Open(sqliteDriver, dbPath+"?mode=ro")
	if err != nil {
		return &ParseResult{}, nil
	}
	defer db.Close()

	entries, err := readHermesAgentUsage(db)
	if err != nil {
		return &ParseResult{Entries: dedupeTokenEntriesByKey(entries)}, err
	}

	events, err := readHermesAgentSessions(db)
	if err != nil {
		return &ParseResult{Entries: dedupeTokenEntriesByKey(entries), Events: events}, err
	}

	return &ParseResult{Entries: dedupeTokenEntriesByKey(entries), Events: events}, nil
}

func parseHermesAgentDBToSink(dbPath string, sink fullReportFileSink) error {
	db, err := sql.Open(sqliteDriver, dbPath+"?mode=ro")
	if err != nil {
		return nil
	}
	defer db.Close()
	if err := readHermesAgentUsageToSink(db, sink); err != nil {
		return err
	}
	return readHermesAgentSessionsToSink(db, sink)
}

func readHermesAgentUsage(db *sql.DB) ([]TokenEntry, error) {
	var entries []TokenEntry
	err := readHermesAgentUsageWithEmit(db, func(entry TokenEntry) error {
		entries = append(entries, entry)
		return nil
	})
	return entries, err
}

func readHermesAgentUsageToSink(db *sql.DB, sink fullReportFileSink) error {
	return readHermesAgentUsageWithEmit(db, sink.AddEntry)
}

func readHermesAgentUsageWithEmit(db *sql.DB, emit func(TokenEntry) error) error {
	rows, err := db.Query(`
		SELECT id,
		       COALESCE(model, 'unknown'),
		       COALESCE(source, 'unknown'),
		       started_at,
		       COALESCE(input_tokens, 0),
		       COALESCE(output_tokens, 0),
		       COALESCE(cache_read_tokens, 0),
		       COALESCE(cache_write_tokens, 0),
		       COALESCE(reasoning_tokens, 0)
		FROM sessions
		WHERE started_at IS NOT NULL
		ORDER BY started_at
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var sessionID, model, project string
		var startedAt float64
		var input, output, cacheRead, cacheWrite, reasoning int64

		if err := rows.Scan(&sessionID, &model, &project, &startedAt, &input, &output, &cacheRead, &cacheWrite, &reasoning); err != nil {
			continue
		}
		if input+output+cacheRead+cacheWrite+reasoning == 0 {
			continue
		}

		ts := hermesAgentTimeFromEpoch(startedAt)
		if ts.IsZero() {
			continue
		}

		// DedupKey was historically "hermes-agent:<sessionID>", but if the
		// user duplicates a session row (e.g. by forking an agent into a
		// new session that copies started_at + token counters), the new
		// sessionID makes the row look brand new and the tokens are
		// re-counted. Use a content fingerprint that does NOT include
		// sessionID so forked snapshots collapse onto the original. Project
		// is intentionally excluded too: hermes-agent rewrites its source
		// column on resume, which would otherwise re-create the same
		// double-count bug a different way.
		_ = sessionID
		if err := emit(TokenEntry{
			Source:                "hermes-agent",
			Model:                 model,
			Project:               project,
			Timestamp:             ts,
			InputTokens:           input,
			OutputTokens:          output,
			CachedInputTokens:     cacheRead + cacheWrite,
			ReasoningOutputTokens: reasoning,
			DedupKey: contentDedupKey(
				"hermes-agent", ts, model,
				input, output, cacheRead+cacheWrite, reasoning,
			),
		}); err != nil {
			return err
		}
	}
	// On corruption or an interrupted read, Next() returns false early and
	// hides the reason in rows.Err(). Ignoring it truncates the result and
	// swallows the error, so tokens come out low while the scan reports
	// success.
	if err := rows.Err(); err != nil {
		return err
	}
	return nil
}

func readHermesAgentSessions(db *sql.DB) ([]SessionEvent, error) {
	var events []SessionEvent
	err := readHermesAgentSessionsWithEmit(db, func(event SessionEvent) error {
		events = append(events, event)
		return nil
	})
	return events, err
}

func readHermesAgentSessionsToSink(db *sql.DB, sink fullReportFileSink) error {
	return readHermesAgentSessionsWithEmit(db, sink.AddEvent)
}

func readHermesAgentSessionsWithEmit(db *sql.DB, emit func(SessionEvent) error) error {
	// The role column holds user, assistant, tool and session_meta. Following
	// claude-code, tool rows count as session events for active time and
	// MessageCount, without which any session that used tools reads far too
	// low. session_meta is bookkeeping rather than conversation.
	//
	// Collapsing every non-user role to "assistant" is safe because
	// ExtractSessions counts UserMessageCount off role == "user" separately.
	rows, err := db.Query(`
		SELECT m.session_id,
		       COALESCE(s.source, 'unknown'),
		       m.role,
		       m.timestamp
		FROM messages m
		LEFT JOIN sessions s ON s.id = m.session_id
		WHERE m.session_id IS NOT NULL AND m.session_id != ''
		  AND m.timestamp IS NOT NULL
		  AND m.role IS NOT NULL
		  AND m.role != 'session_meta'
		ORDER BY m.timestamp
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var sessionID, project, role string
		var tsEpoch float64

		if err := rows.Scan(&sessionID, &project, &role, &tsEpoch); err != nil {
			continue
		}

		ts := hermesAgentTimeFromEpoch(tsEpoch)
		if ts.IsZero() {
			continue
		}

		eventRole := "assistant"
		if role == "user" {
			eventRole = "user"
		}

		if err := emit(SessionEvent{
			SessionID: sessionID,
			Source:    "hermes-agent",
			Project:   project,
			Timestamp: ts,
			Role:      eventRole,
		}); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return nil
}

// hermesAgentTimeFromEpoch turns a hermes-agent epoch-seconds REAL value into time.Time.
// The result is UTC; AggregateToBuckets decides which half-hour it lands in.
func hermesAgentTimeFromEpoch(epoch float64) time.Time {
	if epoch <= 0 || math.IsNaN(epoch) || math.IsInf(epoch, 0) {
		return time.Time{}
	}
	sec := int64(epoch)
	nsec := int64((epoch - float64(sec)) * float64(time.Second))
	return time.Unix(sec, nsec).UTC()
}
