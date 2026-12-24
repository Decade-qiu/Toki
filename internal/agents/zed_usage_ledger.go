package agents

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
)

// zedRequestLedger anchors the first-observed timestamp of each Zed
// request_token_usage entry. Zed threads store no per-message timestamps, only
// thread-level created_at/updated_at. Without anchoring, resuming an older
// thread shifts every historical request to the new updated_at bucket, causing
// cumulative monthly shards to double-count prior turns.
type zedRequestLedger struct {
	path string
	db   *sql.DB
	lock *flock.Flock
}

type zedRequestAnchorKey struct {
	ThreadID string
	ReqID    string
}

func zedRequestLedgerPath(stateDir string) string {
	return statePathIn(stateDir, "zed-usage.db")
}

func openZedRequestLedger(ctx context.Context, stateDir string) (*zedRequestLedger, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	path := zedRequestLedgerPath(stateDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("zed: create usage ledger directory: %w", err)
	}
	lock := flock.New(path + ".lock")
	acquired, err := lock.TryLockContext(ctx, 100*time.Millisecond)
	if err != nil {
		return nil, fmt.Errorf("zed: acquire usage ledger lock: %w", err)
	}
	if !acquired {
		return nil, errors.New("zed: usage ledger lock was not acquired")
	}

	db, err := sql.Open(sqliteDriver, path)
	if err != nil {
		_ = lock.Unlock()
		return nil, fmt.Errorf("zed: open usage ledger: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	ledger := &zedRequestLedger{path: path, db: db, lock: lock}
	if err := ledger.init(ctx); err != nil {
		_ = ledger.close()
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = ledger.close()
		return nil, fmt.Errorf("zed: secure usage ledger permissions: %w", err)
	}
	return ledger, nil
}

func (l *zedRequestLedger) close() error {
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

func (l *zedRequestLedger) init(ctx context.Context) error {
	for _, stmt := range []string{
		`PRAGMA busy_timeout=5000`,
		`CREATE TABLE IF NOT EXISTS zed_request_anchors (
			thread_id TEXT NOT NULL,
			req_id TEXT NOT NULL,
			first_seen_ns INTEGER NOT NULL,
			PRIMARY KEY (thread_id, req_id)
		)`,
	} {
		if _, err := l.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("zed: init usage ledger: %w", err)
		}
	}
	return nil
}

// anchorTimestamps resolves each request's stable timestamp in one transaction,
// preserving previously recorded timestamps and recording newly observed ones.
func (l *zedRequestLedger) anchorTimestamps(ctx context.Context, candidates map[zedRequestAnchorKey]time.Time) (map[zedRequestAnchorKey]time.Time, error) {
	resolved := make(map[zedRequestAnchorKey]time.Time, len(candidates))
	if len(candidates) == 0 {
		return resolved, nil
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	selectStmt, err := tx.PrepareContext(ctx, `SELECT first_seen_ns FROM zed_request_anchors WHERE thread_id=? AND req_id=?`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = selectStmt.Close() }()

	insertStmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO zed_request_anchors(thread_id, req_id, first_seen_ns) VALUES (?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = insertStmt.Close() }()

	for key, fallback := range candidates {
		if fallback.IsZero() {
			continue
		}
		var storedNS int64
		err := selectStmt.QueryRowContext(ctx, key.ThreadID, key.ReqID).Scan(&storedNS)
		if err == nil && storedNS > 0 {
			resolved[key] = time.Unix(0, storedNS).UTC()
			continue
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		ts := fallback.UTC()
		if _, err := insertStmt.ExecContext(ctx, key.ThreadID, key.ReqID, ts.UnixNano()); err != nil {
			return nil, err
		}
		resolved[key] = ts
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return resolved, nil
}
