package agents

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofrs/flock"
)

const droidUsageLedgerVersion = 1

type droidUsageCounters struct {
	Input         int64
	Output        int64
	CacheRead     int64
	CacheCreation int64
	Reasoning     int64
}

func (c droidUsageCounters) total() int64 {
	return c.Input + c.Output + c.CacheRead + c.CacheCreation + c.Reasoning
}

func (c droidUsageCounters) add(other droidUsageCounters) droidUsageCounters {
	c.Input += other.Input
	c.Output += other.Output
	c.CacheRead += other.CacheRead
	c.CacheCreation += other.CacheCreation
	c.Reasoning += other.Reasoning
	return c
}

func (c droidUsageCounters) delta(previous droidUsageCounters) droidUsageCounters {
	return droidUsageCounters{
		Input:         droidCounterDelta(c.Input, previous.Input),
		Output:        droidCounterDelta(c.Output, previous.Output),
		CacheRead:     droidCounterDelta(c.CacheRead, previous.CacheRead),
		CacheCreation: droidCounterDelta(c.CacheCreation, previous.CacheCreation),
		Reasoning:     droidCounterDelta(c.Reasoning, previous.Reasoning),
	}
}

func droidCounterDelta(current, previous int64) int64 {
	if current < previous {
		return current
	}
	return current - previous
}

func (c droidUsageCounters) decreasedFrom(previous droidUsageCounters) bool {
	return c.Input < previous.Input ||
		c.Output < previous.Output ||
		c.CacheRead < previous.CacheRead ||
		c.CacheCreation < previous.CacheCreation ||
		c.Reasoning < previous.Reasoning
}

type droidSessionSnapshot struct {
	SessionID      string
	Model          string
	Project        string
	FirstActivity  time.Time
	LatestActivity time.Time
	ObservedAt     time.Time
	Usage          droidUsageCounters
	SkillCounts    map[string]int
}

type droidUsageLedger struct {
	path string
	db   *sql.DB
	lock *flock.Flock
}

type droidUsageLedgerSession struct {
	SessionID      string
	Model          string
	Project        string
	FirstActivity  time.Time
	LatestActivity time.Time
	ObservedAt     time.Time
	Usage          droidUsageCounters
	SkillCounts    map[string]int
}

func droidUsageLedgerPath(stateDir string) string {
	return statePathIn(stateDir, "droid-usage.db")
}

func openDroidUsageLedger(ctx context.Context, stateDir string) (*droidUsageLedger, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	path := droidUsageLedgerPath(stateDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("droid: create usage ledger directory: %w", err)
	}
	lock := flock.New(path + ".lock")
	acquired, err := lock.TryLockContext(ctx, 100*time.Millisecond)
	if err != nil {
		return nil, fmt.Errorf("droid: acquire usage ledger lock: %w", err)
	}
	if !acquired {
		return nil, errors.New("droid: usage ledger lock was not acquired")
	}

	db, err := sql.Open(sqliteDriver, path)
	if err != nil {
		_ = lock.Unlock()
		return nil, fmt.Errorf("droid: open usage ledger: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	ledger := &droidUsageLedger{path: path, db: db, lock: lock}
	if err := ledger.init(ctx); err != nil {
		_ = ledger.close()
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = ledger.close()
		return nil, fmt.Errorf("droid: secure usage ledger permissions: %w", err)
	}
	return ledger, nil
}

func (l *droidUsageLedger) close() error {
	if l == nil {
		return nil
	}
	var closeErr error
	if l.db != nil {
		closeErr = l.db.Close()
	}
	if l.lock != nil {
		if err := l.lock.Unlock(); err != nil && closeErr == nil {
			closeErr = err
		}
	}
	return closeErr
}

func (l *droidUsageLedger) init(ctx context.Context) error {
	statements := []string{
		`PRAGMA busy_timeout=5000`,
		`CREATE TABLE IF NOT EXISTS droid_usage_meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS droid_usage_sessions (
			session_id TEXT PRIMARY KEY,
			model TEXT NOT NULL,
			project TEXT NOT NULL,
			first_activity_ns INTEGER NOT NULL,
			latest_activity_ns INTEGER NOT NULL,
			observed_at_ns INTEGER NOT NULL,
			input_tokens INTEGER NOT NULL,
			output_tokens INTEGER NOT NULL,
			cache_read_tokens INTEGER NOT NULL,
			cache_creation_tokens INTEGER NOT NULL,
			reasoning_tokens INTEGER NOT NULL,
			skill_counts_json TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS droid_usage_buckets (
			session_id TEXT NOT NULL,
			bucket_start_ns INTEGER NOT NULL,
			input_tokens INTEGER NOT NULL,
			output_tokens INTEGER NOT NULL,
			cache_read_tokens INTEGER NOT NULL,
			cache_creation_tokens INTEGER NOT NULL,
			reasoning_tokens INTEGER NOT NULL,
			skill_counts_json TEXT NOT NULL,
			PRIMARY KEY (session_id, bucket_start_ns)
		)`,
	}
	for _, statement := range statements {
		if _, err := l.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("droid: initialize usage ledger %s: %w", l.path, err)
		}
	}

	var version string
	err := l.db.QueryRowContext(ctx, `SELECT value FROM droid_usage_meta WHERE key='version'`).Scan(&version)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := l.db.ExecContext(ctx, `INSERT INTO droid_usage_meta(key, value) VALUES('version', ?)`, droidUsageLedgerVersion); err != nil {
			return fmt.Errorf("droid: initialize usage ledger version: %w", err)
		}
	case err != nil:
		return fmt.Errorf("droid: read usage ledger version: %w", err)
	case version != fmt.Sprint(droidUsageLedgerVersion):
		return fmt.Errorf("droid: unsupported usage ledger version %s", version)
	}
	return nil
}

func (l *droidUsageLedger) reconcile(ctx context.Context, snapshots []droidSessionSnapshot) ([]TokenEntry, error) {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("droid: begin usage ledger update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, snapshot := range snapshots {
		if err := checkContext(ctx); err != nil {
			return nil, err
		}
		if err := reconcileDroidSessionSnapshot(tx, snapshot); err != nil {
			return nil, err
		}
	}
	entries, err := readDroidUsageLedgerEntries(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("droid: commit usage ledger update: %w", err)
	}
	return entries, nil
}

func reconcileDroidSessionSnapshot(tx *sql.Tx, snapshot droidSessionSnapshot) error {
	snapshot.SessionID = strings.TrimSpace(snapshot.SessionID)
	if snapshot.SessionID == "" || snapshot.FirstActivity.IsZero() {
		return nil
	}
	if snapshot.LatestActivity.IsZero() {
		snapshot.LatestActivity = snapshot.FirstActivity
	}
	if snapshot.ObservedAt.IsZero() {
		snapshot.ObservedAt = snapshot.LatestActivity
	}
	snapshot.SkillCounts = mergeSkillCounts(nil, snapshot.SkillCounts)

	current, found, err := readDroidUsageLedgerSession(tx, snapshot.SessionID)
	if err != nil {
		return err
	}
	if snapshot.Usage.total() == 0 {
		return nil
	}
	if found && snapshot.ObservedAt.Before(current.ObservedAt) {
		return nil
	}
	if found && !snapshot.ObservedAt.After(current.ObservedAt) && snapshot.Usage.decreasedFrom(current.Usage) {
		return nil
	}

	model := strings.TrimSpace(snapshot.Model)
	if model == "" {
		model = "unknown"
	}
	project := strings.TrimSpace(snapshot.Project)
	if project == "" {
		project = "unknown"
	}
	bucketActivity := snapshot.FirstActivity
	usageDelta := snapshot.Usage
	skillDelta := snapshot.SkillCounts
	if found {
		if current.Usage.total() > 0 {
			model = current.Model
			project = current.Project
		}
		bucketActivity = snapshot.LatestActivity
		usageDelta = snapshot.Usage.delta(current.Usage)
		skillDelta = droidSkillCountDelta(snapshot.SkillCounts, current.SkillCounts)
		snapshot.FirstActivity = current.FirstActivity
		snapshot.LatestActivity = laterTime(current.LatestActivity, snapshot.LatestActivity)
		snapshot.ObservedAt = laterTime(current.ObservedAt, snapshot.ObservedAt)
	}

	if usageDelta.total() > 0 {
		if err := addDroidUsageLedgerBucket(tx, snapshot.SessionID, bucketActivity, usageDelta, skillDelta); err != nil {
			return err
		}
	} else if found {
		snapshot.SkillCounts = current.SkillCounts
	}
	skillCountsJSON, err := json.Marshal(snapshot.SkillCounts)
	if err != nil {
		return fmt.Errorf("droid: marshal session skill counts: %w", err)
	}
	_, err = tx.Exec(`INSERT INTO droid_usage_sessions(
			session_id, model, project, first_activity_ns, latest_activity_ns, observed_at_ns,
			input_tokens, output_tokens, cache_read_tokens, cache_creation_tokens, reasoning_tokens,
			skill_counts_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(session_id) DO UPDATE SET
			model=excluded.model,
			project=excluded.project,
			first_activity_ns=excluded.first_activity_ns,
			latest_activity_ns=excluded.latest_activity_ns,
			observed_at_ns=excluded.observed_at_ns,
			input_tokens=excluded.input_tokens,
			output_tokens=excluded.output_tokens,
			cache_read_tokens=excluded.cache_read_tokens,
			cache_creation_tokens=excluded.cache_creation_tokens,
			reasoning_tokens=excluded.reasoning_tokens,
			skill_counts_json=excluded.skill_counts_json`,
		snapshot.SessionID, model, project,
		snapshot.FirstActivity.UnixNano(), snapshot.LatestActivity.UnixNano(), snapshot.ObservedAt.UnixNano(),
		snapshot.Usage.Input, snapshot.Usage.Output, snapshot.Usage.CacheRead,
		snapshot.Usage.CacheCreation, snapshot.Usage.Reasoning, string(skillCountsJSON))
	if err != nil {
		return fmt.Errorf("droid: update session usage ledger %s: %w", snapshot.SessionID, err)
	}
	return nil
}

func readDroidUsageLedgerSession(tx *sql.Tx, sessionID string) (droidUsageLedgerSession, bool, error) {
	var session droidUsageLedgerSession
	var firstActivityNS, latestActivityNS, observedAtNS int64
	var skillCountsJSON string
	err := tx.QueryRow(`SELECT
			model, project, first_activity_ns, latest_activity_ns, observed_at_ns,
			input_tokens, output_tokens, cache_read_tokens, cache_creation_tokens, reasoning_tokens,
			skill_counts_json
		FROM droid_usage_sessions WHERE session_id=?`, sessionID).Scan(
		&session.Model, &session.Project, &firstActivityNS, &latestActivityNS, &observedAtNS,
		&session.Usage.Input, &session.Usage.Output, &session.Usage.CacheRead,
		&session.Usage.CacheCreation, &session.Usage.Reasoning, &skillCountsJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return droidUsageLedgerSession{}, false, nil
	}
	if err != nil {
		return droidUsageLedgerSession{}, false, fmt.Errorf("droid: read session usage ledger %s: %w", sessionID, err)
	}
	session.SessionID = sessionID
	session.FirstActivity = time.Unix(0, firstActivityNS)
	session.LatestActivity = time.Unix(0, latestActivityNS)
	session.ObservedAt = time.Unix(0, observedAtNS)
	if err := json.Unmarshal([]byte(skillCountsJSON), &session.SkillCounts); err != nil {
		return droidUsageLedgerSession{}, false, fmt.Errorf("droid: decode session skill counts %s: %w", sessionID, err)
	}
	return session, true, nil
}

func addDroidUsageLedgerBucket(tx *sql.Tx, sessionID string, activity time.Time, usage droidUsageCounters, skillCounts map[string]int) error {
	bucketStart := RoundToHalfHour(activity).UTC().UnixNano()
	var current droidUsageCounters
	var skillCountsJSON string
	err := tx.QueryRow(`SELECT
			input_tokens, output_tokens, cache_read_tokens, cache_creation_tokens, reasoning_tokens,
			skill_counts_json
		FROM droid_usage_buckets WHERE session_id=? AND bucket_start_ns=?`, sessionID, bucketStart).Scan(
		&current.Input, &current.Output, &current.CacheRead, &current.CacheCreation, &current.Reasoning,
		&skillCountsJSON)
	currentSkillCounts := map[string]int{}
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return fmt.Errorf("droid: read usage bucket %s/%d: %w", sessionID, bucketStart, err)
	default:
		if err := json.Unmarshal([]byte(skillCountsJSON), &currentSkillCounts); err != nil {
			return fmt.Errorf("droid: decode bucket skill counts %s/%d: %w", sessionID, bucketStart, err)
		}
	}
	current = current.add(usage)
	currentSkillCounts = addSkillCounts(currentSkillCounts, skillCounts)
	encodedSkillCounts, err := json.Marshal(currentSkillCounts)
	if err != nil {
		return fmt.Errorf("droid: marshal bucket skill counts: %w", err)
	}
	_, err = tx.Exec(`INSERT INTO droid_usage_buckets(
			session_id, bucket_start_ns, input_tokens, output_tokens, cache_read_tokens,
			cache_creation_tokens, reasoning_tokens, skill_counts_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(session_id, bucket_start_ns) DO UPDATE SET
			input_tokens=excluded.input_tokens,
			output_tokens=excluded.output_tokens,
			cache_read_tokens=excluded.cache_read_tokens,
			cache_creation_tokens=excluded.cache_creation_tokens,
			reasoning_tokens=excluded.reasoning_tokens,
			skill_counts_json=excluded.skill_counts_json`,
		sessionID, bucketStart, current.Input, current.Output, current.CacheRead,
		current.CacheCreation, current.Reasoning, string(encodedSkillCounts))
	if err != nil {
		return fmt.Errorf("droid: update usage bucket %s/%d: %w", sessionID, bucketStart, err)
	}
	return nil
}

func readDroidUsageLedgerEntries(ctx context.Context, tx *sql.Tx) ([]TokenEntry, error) {
	rows, err := tx.QueryContext(ctx, `SELECT
			s.session_id, s.model, s.project, b.bucket_start_ns,
			b.input_tokens, b.output_tokens, b.cache_read_tokens,
			b.cache_creation_tokens, b.reasoning_tokens, b.skill_counts_json
		FROM droid_usage_buckets b
		JOIN droid_usage_sessions s ON s.session_id=b.session_id
		ORDER BY s.session_id, b.bucket_start_ns`)
	if err != nil {
		return nil, fmt.Errorf("droid: read usage ledger entries: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var entries []TokenEntry
	for rows.Next() {
		var entry TokenEntry
		var sessionID string
		var bucketStartNS int64
		var skillCountsJSON string
		if err := rows.Scan(
			&sessionID, &entry.Model, &entry.Project, &bucketStartNS,
			&entry.InputTokens, &entry.OutputTokens, &entry.CachedInputTokens,
			&entry.CacheCreationInputTokens, &entry.ReasoningOutputTokens, &skillCountsJSON,
		); err != nil {
			return nil, fmt.Errorf("droid: scan usage ledger entry: %w", err)
		}
		if err := json.Unmarshal([]byte(skillCountsJSON), &entry.SkillCounts); err != nil {
			return nil, fmt.Errorf("droid: decode usage ledger entry skills %s/%d: %w", sessionID, bucketStartNS, err)
		}
		entry.Source = droidSource
		entry.Timestamp = time.Unix(0, bucketStartNS).UTC()
		entry.Skills = skillNames(entry.SkillCounts)
		entry.DedupKey = fmt.Sprintf("%s:session:%s:%s:bucket:%d", droidSource, sessionID, entry.Model, bucketStartNS)
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("droid: iterate usage ledger entries: %w", err)
	}
	return entries, nil
}

func droidSkillCountDelta(current, previous map[string]int) map[string]int {
	delta := map[string]int{}
	for skill, count := range current {
		if count <= 0 {
			continue
		}
		if difference := count - previous[skill]; difference > 0 {
			delta[skill] = difference
		}
	}
	return delta
}

func addSkillCounts(current, delta map[string]int) map[string]int {
	out := mergeSkillCounts(nil, current)
	if out == nil {
		out = map[string]int{}
	}
	for skill, count := range delta {
		if count > 0 {
			out[skill] += count
		}
	}
	return out
}

func laterTime(left, right time.Time) time.Time {
	if right.After(left) {
		return right
	}
	return left
}
