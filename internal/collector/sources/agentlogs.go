package sources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/decade-app/decade/internal/agents"
	"github.com/decade-app/decade/internal/domain"
	"github.com/decade-app/decade/internal/pricing"
)

// AgentLogs turns one pass of the local agent log parsers into Decade's usage
// events.
//
// It reports a full snapshot rather than a delta: the parsers always return
// everything they can still see on disk, and the store merges that into the
// history it already holds.
type AgentLogs struct {
	dataDir  string
	lastHost atomic.Value
}

func NewAgentLogs(dataDir string) *AgentLogs {
	return &AgentLogs{dataDir: dataDir}
}

func (s *AgentLogs) ID() string {
	return "agent-logs"
}

func (s *AgentLogs) FullSnapshot() bool {
	return true
}

func (s *AgentLogs) Hostname() string {
	if v, ok := s.lastHost.Load().(string); ok {
		return v
	}
	return ""
}

func (s *AgentLogs) Scan(ctx context.Context) ([]domain.UsageEvent, error) {
	return s.scan(ctx, false)
}

func (s *AgentLogs) ScanFresh(ctx context.Context) ([]domain.UsageEvent, error) {
	return s.scan(ctx, true)
}

func (s *AgentLogs) scan(ctx context.Context, fresh bool) ([]domain.UsageEvent, error) {
	dataDir := strings.TrimSpace(s.dataDir)
	if dataDir == "" {
		return nil, errors.New("data directory is required")
	}

	stateDir := filepath.Join(dataDir, "collector")
	cursorDir := filepath.Join(stateDir, "cursor-cache")
	for _, dir := range []string{stateDir, cursorDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create %s: %w", dir, err)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return nil, fmt.Errorf("secure %s: %w", dir, err)
		}
	}

	result, err := agents.Collect(ctx, agents.Options{
		ForceReparse:          fresh,
		StateDir:              stateDir,
		CursorCachePath:       filepath.Join(cursorDir, "usage.csv"),
		CursorCredentialsPath: filepath.Join(dataDir, "cursor-credentials.json"),
	})
	if err != nil {
		return nil, err
	}
	if host := strings.TrimSpace(result.Hostname); host != "" {
		s.lastHost.Store(host)
	}
	return convertAgentResult(result)
}

func convertAgentResult(result agents.Result) ([]domain.UsageEvent, error) {
	events := make([]domain.UsageEvent, 0, len(result.Buckets)+len(result.Sessions))

	for _, bucket := range result.Buckets {
		at, err := parseAgentTime(bucket.BucketStart)
		if err != nil {
			return nil, fmt.Errorf("bucket %s/%s has an unusable bucketStart %q: %w",
				bucket.Source, bucket.Model, bucket.BucketStart, err)
		}
		events = append(events, domain.UsageEvent{
			EventID: eventID("bucket", bucket.Hostname, bucket.Source, bucket.Model,
				bucket.Project, at.UTC().Format(time.RFC3339Nano)),
			RecordType:                 domain.UsageRecordBucket,
			Hostname:                   bucket.Hostname,
			Source:                     bucket.Source,
			Model:                      bucket.Model,
			ModelFamily:                pricing.Family(bucket.Model),
			Project:                    bucket.Project,
			Timestamp:                  at,
			InputTokens:                bucket.InputTokens,
			OutputTokens:               bucket.OutputTokens,
			CachedInputTokens:          bucket.CachedInputTokens,
			CacheCreationInputTokens:   bucket.CacheCreationInputTokens,
			CacheCreation1hInputTokens: bucket.CacheCreation1hInputTokens,
			ReasoningOutputTokens:      bucket.ReasoningOutputTokens,
			Skills:                     append([]string(nil), bucket.Skills...),
			SkillTokens:                bucket.SkillTokens,
			SkillCounts:                bucketSkillCounts(bucket),
			MCPCounts:                  copyCounts(bucket.MCPCounts),
		})
	}

	for _, session := range result.Sessions {
		at, err := parseAgentTime(session.FirstMessageAt)
		if err != nil {
			return nil, fmt.Errorf("session %s/%s has an unusable firstMessageAt %q: %w",
				session.Source, session.SessionHash, session.FirstMessageAt, err)
		}
		id := strings.TrimSpace(session.SessionHash)
		if id == "" {
			id = eventID(session.Hostname, session.Source, session.Project, session.FirstMessageAt)
		}
		var last *time.Time
		if parsed, err := parseAgentTime(session.LastMessageAt); err == nil {
			last = &parsed
		}
		events = append(events, domain.UsageEvent{
			EventID:          eventID("session", session.Hostname, session.Source, id),
			RecordType:       domain.UsageRecordSession,
			Hostname:         session.Hostname,
			Source:           session.Source,
			Model:            "session",
			Project:          session.Project,
			SessionID:        id,
			Timestamp:        at,
			LastMessageAt:    last,
			Skills:           append([]string(nil), session.Skills...),
			MessageCount:     session.MessageCount,
			UserMessageCount: session.UserMessageCount,
			DurationSeconds:  session.DurationSeconds,
			ActiveSeconds:    session.ActiveSeconds,
		})
	}

	return domain.DeduplicateEvents(events), nil
}

func bucketSkillCounts(bucket agents.BucketPayload) map[string]int {
	// A long turn can cross a bucket boundary without loading its skill again.
	if len(bucket.SkillTokens) > 0 {
		return copyCounts(bucket.SkillCounts)
	}
	return skillCounts(bucket.SkillCounts, bucket.Skills)
}

// skillCounts prefers the per-skill counters and falls back to counting the
// name list, which is what older parsers emit.
func skillCounts(counts map[string]int, names []string) map[string]int {
	if copied := copyCounts(counts); len(copied) > 0 {
		return copied
	}
	var out map[string]int
	for _, name := range names {
		if name = strings.TrimSpace(name); name != "" {
			if out == nil {
				out = make(map[string]int)
			}
			out[name]++
		}
	}
	return out
}

func copyCounts(in map[string]int) map[string]int {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]int, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func parseAgentTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05Z07:00",
	} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.UTC(), nil
		}
	}
	return time.Time{}, errors.New("unrecognized timestamp layout")
}

// eventID is the stable identity a row keeps across scans. The store merges on
// it, so the inputs must be exactly the fields that make two observations the
// same row.
func eventID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:16])
}
