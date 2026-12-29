package agents

import (
	"encoding/json"
	"os"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

// A parser upgrade is the only time we can compare the same logs under both
// parsers. Retain the old totals and file coverage until a clean rescan, even
// if another source opens and upgrades the shared cache first.
const codexMigrationKey = "codex_pre49"

type codexBucketKey struct{ Model, Project, Start string }

type codexMigration struct {
	Sizes   map[string]int64
	Buckets []BucketPayload
	// Only pre-upgrade contributors can make a historical correction unsafe.
	Contributions map[string][]codexBucketKey
	blocked       map[codexBucketKey]bool
}

func (m *codexMigration) rememberFile(path string, size int64, entries []TokenEntry) {
	if m.Contributions == nil {
		m.Contributions = make(map[string][]codexBucketKey)
	}
	m.Sizes[path] = size
	keys := make(map[codexBucketKey]bool)
	for _, e := range entries {
		k := codexBucketKey{e.Model, e.Project, RoundToHalfHour(e.Timestamp).UTC().Format(time.RFC3339)}
		if !keys[k] {
			m.Contributions[path] = append(m.Contributions[path], k)
			keys[k] = true
		}
	}
}

// A malformed line doesn't prevent caching the usable rows. Defer only
// corrections to buckets the old parser attributed to that file.
func (m *codexMigration) observe(path string, state json.RawMessage) {
	if m == nil {
		return
	}
	if _, old := m.Sizes[path]; !old {
		return
	}
	var file codexParseCacheState
	if json.Unmarshal(state, &file) == nil && !file.Degraded {
		return
	}
	if m.blocked == nil {
		m.blocked = make(map[codexBucketKey]bool)
	}
	for _, k := range m.Contributions[path] {
		m.blocked[k] = true
	}
}

func (s *scanCacheStore) rememberCodexUsage() error {
	// Prefer what the old collector actually reported. Reconstruct from
	// individual files only if no aggregate was saved (e.g. after rebuild).
	m := codexMigration{Sizes: make(map[string]int64)}
	var snapshot []byte
	if err := s.db.QueryRow("SELECT buckets_json FROM scan_source_snapshots WHERE source='codex'").Scan(&snapshot); err == nil {
		if json.Unmarshal(snapshot, &m.Buckets) != nil {
			m.Buckets = nil
		}
	}
	rows, err := s.db.Query(`SELECT path, size, entries_json
        FROM scan_files WHERE source='codex' ORDER BY path`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	var entries []TokenEntry
	for rows.Next() {
		var path string
		var size int64
		var data []byte
		if err := rows.Scan(&path, &size, &data); err != nil {
			return err
		}
		var file []TokenEntry
		if json.Unmarshal(data, &file) != nil {
			return nil
		}
		m.rememberFile(path, size, file)
		if m.Buckets == nil {
			entries = append(entries, file...)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(m.Sizes) == 0 {
		return nil
	}
	if m.Buckets == nil {
		m.Buckets = codexBuckets(entries)
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT OR IGNORE INTO scan_cache_meta(key,value) VALUES(?,?)", codexMigrationKey, string(data))
	return err
}

func codexBuckets(entries []TokenEntry) []BucketPayload {
	return AggregateToBuckets(dedupeTokenEntriesByKey(dedupeCodexInheritedReplay(entries)))
}

func (s *scanCacheStore) pendingCodexMigration() *codexMigration {
	var data []byte
	var m codexMigration
	if s.tx.QueryRow("SELECT value FROM scan_cache_meta WHERE key=?", codexMigrationKey).Scan(&data) != nil || json.Unmarshal(data, &m) != nil {
		return nil
	}
	return &m
}

// Never infer a deletion from missing logs. Only a re-observed bucket can
// supersede the exact counters that the old parser previously reported.
func (m *codexMigration) reconcile(seen map[string]bool, buckets []BucketPayload) bool {
	for path, size := range m.Sizes {
		if !seen[path] {
			return false
		}
		info, err := os.Stat(path)
		if err != nil || info.Size() < size {
			return false
		}
	}
	// A pending migration written before file attribution was recorded
	// cannot safely narrow the scope of a malformed file.
	if m.blocked != nil && m.Contributions == nil {
		return false
	}
	complete := true
	previous := make(map[codexBucketKey]*BucketPayload, len(m.Buckets))
	for i := range m.Buckets {
		b := &m.Buckets[i]
		previous[codexBucketKey{b.Model, b.Project, b.BucketStart}] = b
	}
	for i := range buckets {
		b := &buckets[i]
		if b.Source != codexSource {
			continue
		}
		k := codexBucketKey{b.Model, b.Project, b.BucketStart}
		old := previous[k]
		if old != nil && (old.InputTokens > b.InputTokens || old.OutputTokens > b.OutputTokens ||
			old.CachedInputTokens > b.CachedInputTokens || old.CacheCreationInputTokens > b.CacheCreationInputTokens ||
			old.ReasoningOutputTokens > b.ReasoningOutputTokens) {
			if m.blocked[k] {
				complete = false
				continue
			}
			b.PreviousUsage = &domain.TokenCounts{
				Input: old.InputTokens, Output: old.OutputTokens, Cached: old.CachedInputTokens,
				CacheCreation: old.CacheCreationInputTokens, Reasoning: old.ReasoningOutputTokens,
			}
		}
	}
	return complete
}
