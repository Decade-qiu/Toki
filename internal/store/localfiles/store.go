package localfiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

type monthFile struct {
	SchemaVersion int                 `json:"schema_version"`
	Month         string              `json:"month"`
	UpdatedAt     time.Time           `json:"updated_at"`
	Events        []domain.UsageEvent `json:"events"`
	diskEvents    []domain.UsageEvent `json:"-"`
}

type Store struct {
	usageDir string
	mu       sync.Mutex
}

func New(usageDir string) (*Store, error) {
	if strings.TrimSpace(usageDir) == "" {
		return nil, errors.New("usage directory is required")
	}
	if err := os.MkdirAll(usageDir, 0o700); err != nil {
		return nil, fmt.Errorf("create usage directory: %w", err)
	}
	if err := os.Chmod(usageDir, 0o700); err != nil {
		return nil, fmt.Errorf("secure usage directory: %w", err)
	}
	return &Store{usageDir: usageDir}, nil
}

func (s *Store) ReadAll(ctx context.Context) ([]domain.UsageEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readAllLocked(ctx)
}

func (s *Store) ReplaceSource(ctx context.Context, source string, events []domain.UsageEvent) error {
	source = strings.TrimSpace(source)
	if source == "" {
		return errors.New("source is required")
	}

	events = domain.DeduplicateEvents(events)
	for _, event := range events {
		if event.Source != source {
			return fmt.Errorf("event %s belongs to source %q, expected %q", event.EventID, event.Source, source)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	shards, err := s.readShardsLocked(ctx)
	if err != nil {
		return err
	}

	affected := make(map[string]bool)
	for month, shard := range shards {
		filtered := shard.Events[:0]
		for _, event := range shard.Events {
			if event.Source == source {
				affected[month] = true
				continue
			}
			filtered = append(filtered, event)
		}
		shard.Events = filtered
		shards[month] = shard
	}

	for _, event := range events {
		month := event.Timestamp.UTC().Format("2006-01")
		shard := shards[month]
		shard.Month = month
		shard.Events = append(shard.Events, event)
		shards[month] = shard
		affected[month] = true
	}

	months := make([]string, 0, len(affected))
	for month := range affected {
		months = append(months, month)
	}
	sort.Strings(months)

	now := time.Now().UTC()
	for _, month := range months {
		if err := ctx.Err(); err != nil {
			return err
		}
		shard := shards[month]
		shard.SchemaVersion = domain.UsageSchemaVersion
		shard.Month = month
		shard.UpdatedAt = now
		shard.Events = domain.DeduplicateEvents(shard.Events)
		if err := s.writeShardLocked(shard); err != nil {
			return fmt.Errorf("write usage shard %s: %w", month, err)
		}
	}
	return nil
}

// Merge folds a full collector scan into the stored history, keeping any bucket
// the scan no longer reports.
//
// A scan only sees what the agents still keep on disk, and some of them expire
// their own history: Cursor's usage export is a rolling window, so a bucket
// that was visible last month is simply absent today. Overwriting the store
// with each scan would delete that bucket from Decade too, even though it was
// collected correctly at the time. Merging instead keeps every bucket ever
// observed, taking the per-column maximum on re-observation, which is the same
// only-grow rule the event ID's conflict key already implies.
//
// The cost of this is that a parser bug is preserved once written. ReplaceAll
// is the escape hatch for that case.
func (s *Store) Merge(ctx context.Context, events []domain.UsageEvent) error {
	for _, event := range events {
		if err := domain.NormalizeEvent(event).Validate(); err != nil {
			return err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	shards, err := s.readShardsLocked(ctx)
	if err != nil {
		return err
	}

	incomingByMonth := make(map[string][]domain.UsageEvent)
	for _, event := range events {
		month := event.Timestamp.UTC().Format("2006-01")
		incomingByMonth[month] = append(incomingByMonth[month], event)
	}

	months := make([]string, 0, len(incomingByMonth))
	for month := range incomingByMonth {
		months = append(months, month)
	}
	sort.Strings(months)

	now := time.Now().UTC()
	for _, month := range months {
		if err := ctx.Err(); err != nil {
			return err
		}
		existing, existed := shards[month]
		combined := make([]domain.UsageEvent, 0, len(existing.Events)+len(incomingByMonth[month]))
		combined = append(combined, existing.Events...)
		combined = append(combined, incomingByMonth[month]...)
		merged := domain.DeduplicateEvents(combined)
		if existed && existing.SchemaVersion == domain.UsageSchemaVersion && usageEventsEqual(existing.diskEvents, merged) {
			continue
		}
		shard := monthFile{
			SchemaVersion: domain.UsageSchemaVersion,
			Month:         month,
			UpdatedAt:     now,
			Events:        merged,
		}
		if err := s.writeShardLocked(shard); err != nil {
			return fmt.Errorf("write usage shard %s: %w", month, err)
		}
	}
	return nil
}

func usageEventsEqual(a, b []domain.UsageEvent) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !usageEventEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func usageEventEqual(a, b domain.UsageEvent) bool {
	if a.EventID != b.EventID ||
		a.RecordType != b.RecordType ||
		a.Hostname != b.Hostname ||
		a.Source != b.Source ||
		a.Model != b.Model ||
		a.ModelFamily != b.ModelFamily ||
		a.Project != b.Project ||
		a.SessionID != b.SessionID ||
		!a.Timestamp.Equal(b.Timestamp) ||
		a.InputTokens != b.InputTokens ||
		a.OutputTokens != b.OutputTokens ||
		a.CachedInputTokens != b.CachedInputTokens ||
		a.CacheCreationInputTokens != b.CacheCreationInputTokens ||
		a.CacheCreation1hInputTokens != b.CacheCreation1hInputTokens ||
		a.ReasoningOutputTokens != b.ReasoningOutputTokens ||
		a.MessageCount != b.MessageCount ||
		a.UserMessageCount != b.UserMessageCount ||
		a.DurationSeconds != b.DurationSeconds ||
		a.ActiveSeconds != b.ActiveSeconds ||
		a.EstimatedCostCents != b.EstimatedCostCents {
		return false
	}
	if (a.LastMessageAt == nil) != (b.LastMessageAt == nil) {
		return false
	}
	if a.LastMessageAt != nil && !a.LastMessageAt.Equal(*b.LastMessageAt) {
		return false
	}
	return slices.Equal(a.Skills, b.Skills) &&
		maps.Equal(a.SkillTokens, b.SkillTokens) &&
		maps.Equal(a.SkillCounts, b.SkillCounts) &&
		maps.Equal(a.MCPCounts, b.MCPCounts)
}

// ReplaceAll rewrites stored history from a single scan. Merge is what a
// normal refresh uses; this exists so a corrected parser or price catalog can
// be applied to rows that Merge would otherwise preserve unchanged.
//
// When incoming events carry explicit hostnames, stored events belonging to
// other non-empty hostnames (for example, history imported from another
// machine) are preserved so a local rebuild never wipes cross-machine history.
func (s *Store) ReplaceAll(ctx context.Context, events []domain.UsageEvent) error {
	events = domain.DeduplicateEvents(events)
	replaceHosts := make(map[string]bool)
	for _, event := range events {
		if err := event.Validate(); err != nil {
			return err
		}
		if host := strings.TrimSpace(event.Hostname); host != "" {
			replaceHosts[host] = true
		}
	}
	return s.replaceScoped(ctx, replaceHosts, events)
}

// ReplaceHost replaces stored history belonging to hostname (and legacy
// hostless rows) with events while preserving all stored events belonging to
// other non-empty hostnames—even when events is empty.
func (s *Store) ReplaceHost(ctx context.Context, hostname string, events []domain.UsageEvent) error {
	hostname = strings.TrimSpace(hostname)
	if hostname == "" {
		return s.ReplaceAll(ctx, events)
	}
	events = domain.DeduplicateEvents(events)
	replaceHosts := map[string]bool{hostname: true}
	for _, event := range events {
		if err := event.Validate(); err != nil {
			return err
		}
		if host := strings.TrimSpace(event.Hostname); host != "" {
			replaceHosts[host] = true
		}
	}
	return s.replaceScoped(ctx, replaceHosts, events)
}

func (s *Store) replaceScoped(ctx context.Context, replaceHosts map[string]bool, events []domain.UsageEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	existing, err := s.readShardsLocked(ctx)
	if err != nil {
		return err
	}
	replacement := make(map[string]monthFile)

	// Preserve stored events belonging to other machines whenever we know
	// which host(s) this rebuild covers.
	if len(replaceHosts) > 0 {
		for _, shard := range existing {
			for _, event := range shard.Events {
				host := strings.TrimSpace(event.Hostname)
				if host == "" || replaceHosts[host] {
					continue
				}
				month := event.Timestamp.UTC().Format("2006-01")
				dst := replacement[month]
				dst.Month = month
				dst.Events = append(dst.Events, event)
				replacement[month] = dst
			}
		}
	}

	for _, event := range events {
		month := event.Timestamp.UTC().Format("2006-01")
		shard := replacement[month]
		shard.Month = month
		shard.Events = append(shard.Events, event)
		replacement[month] = shard
	}

	months := make([]string, 0, len(replacement))
	for month := range replacement {
		months = append(months, month)
	}
	sort.Strings(months)
	now := time.Now().UTC()
	for _, month := range months {
		if err := ctx.Err(); err != nil {
			return err
		}
		shard := replacement[month]
		shard.SchemaVersion = domain.UsageSchemaVersion
		shard.UpdatedAt = now
		shard.Events = domain.DeduplicateEvents(shard.Events)
		if err := s.writeShardLocked(shard); err != nil {
			return fmt.Errorf("write usage shard %s: %w", month, err)
		}
	}

	for month := range existing {
		if _, keep := replacement[month]; keep {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		path := filepath.Join(s.usageDir, month+".json")
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove obsolete usage shard %s: %w", month, err)
		}
	}
	if err := syncDirectory(s.usageDir); err != nil {
		return fmt.Errorf("sync usage directory: %w", err)
	}
	return nil
}

func (s *Store) readAllLocked(ctx context.Context) ([]domain.UsageEvent, error) {
	shards, err := s.readShardsLocked(ctx)
	if err != nil {
		return nil, err
	}
	var events []domain.UsageEvent
	for _, shard := range shards {
		events = append(events, shard.Events...)
	}
	return domain.DeduplicateEvents(events), nil
}

func (s *Store) readShardsLocked(ctx context.Context) (map[string]monthFile, error) {
	entries, err := os.ReadDir(s.usageDir)
	if err != nil {
		return nil, fmt.Errorf("list usage directory: %w", err)
	}
	shards := make(map[string]monthFile)
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(s.usageDir, entry.Name())
		shard, err := readMonthFile(path)
		if err != nil {
			return nil, err
		}
		shards[shard.Month] = shard
	}
	return shards, nil
}

func readMonthFile(path string) (monthFile, error) {
	file, err := os.Open(path)
	if err != nil {
		return monthFile{}, fmt.Errorf("open usage file %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()

	var shard monthFile
	decoder := json.NewDecoder(io.LimitReader(file, 256<<20))
	if err := decoder.Decode(&shard); err != nil {
		return monthFile{}, fmt.Errorf("decode usage file %s: %w", path, err)
	}
	if shard.SchemaVersion != domain.UsageSchemaVersion {
		return monthFile{}, fmt.Errorf(
			"usage file %s has schema_version %d, expected %d",
			path,
			shard.SchemaVersion,
			domain.UsageSchemaVersion,
		)
	}
	if shard.Month == "" {
		return monthFile{}, fmt.Errorf("usage file %s has no month", path)
	}
	shard.diskEvents = shard.Events
	shard.Events = domain.DeduplicateEvents(shard.Events)
	return shard, nil
}

func (s *Store) writeShardLocked(shard monthFile) error {
	if len(shard.Month) != len("2006-01") {
		return fmt.Errorf("invalid month %q", shard.Month)
	}
	destination := filepath.Join(s.usageDir, shard.Month+".json")
	temp, err := os.CreateTemp(s.usageDir, "."+shard.Month+"-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	committed := false
	defer func() {
		_ = temp.Close()
		if !committed {
			_ = os.Remove(tempPath)
		}
	}()

	if err := temp.Chmod(0o600); err != nil {
		return err
	}
	encoder := json.NewEncoder(temp)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(shard); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, destination); err != nil {
		return err
	}
	if err := syncDirectory(s.usageDir); err != nil {
		return err
	}
	committed = true
	return nil
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	return dir.Sync()
}

// ReadHistory skips writer setup (mkdir/chmod). Include older shards since
// resumed conversations can have their first message months before the query.
func ReadHistory(ctx context.Context, directory string) ([]domain.UsageEvent, error) {
	return (&Store{usageDir: directory}).ReadAll(ctx)
}
