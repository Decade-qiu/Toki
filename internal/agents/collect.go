// Package agents reads the logs that locally installed AI coding agents leave
// on disk and turns them into half-hour token buckets and per-session records.
//
// Everything here is filesystem work. The one exception is Cursor, which keeps
// its usage history server side and is fetched over HTTPS using the login the
// user already has; see cursor.go. Nothing in this package reports anywhere.
package agents

import (
	"context"
	"fmt"
	"strings"
)

// Options places every file the collector writes. Callers pass absolute paths
// so the collector never has to guess at a home directory, and so a test can
// point the whole thing at a temporary tree.
type Options struct {
	// ForceReparse bypasses cached results when rebuilding stored history.
	ForceReparse bool

	// Hostname labels the rows. Buckets and sessions are deduplicated per
	// host, so this has to stay stable across runs on the same machine.
	Hostname string

	// StateDir holds the scan cache and the small per-source state files.
	StateDir string

	// CursorCachePath is where the downloaded Cursor usage CSV is kept.
	CursorCachePath string

	// CursorCredentialsPath is an optional manually supplied Cursor token,
	// used when neither Cursor Desktop nor Cursor Agent is logged in.
	CursorCredentialsPath string
}

// Result is one full pass over everything this machine can see.
type Result struct {
	Hostname string
	Buckets  []BucketPayload
	Sessions []SessionPayload
}

// Collect runs every parser and returns the deduplicated totals.
//
// The result always covers the entire history. Parsers use a cache to avoid
// re-reading log files they have already digested, but the caller wants the
// complete history on every call rather than a delta, because it merges the
// result into a store that is itself the source of truth.
func Collect(ctx context.Context, opts Options) (Result, error) {
	if strings.TrimSpace(opts.StateDir) == "" {
		return Result{}, fmt.Errorf("agents: StateDir is required")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	collectMu.Lock()
	defer collectMu.Unlock()
	applyOptions(opts)

	config := loadConfig()
	if host := strings.TrimSpace(opts.Hostname); host != "" {
		config.Hostname = host
		config.CanonicalHost = host
	}

	scan := scanOptions{
		FullScan:                  opts.ForceReparse,
		Context:                   ctx,
		SkipAutonomyEvents:        true,
		SkipEditLines:             true,
		AllowPreAggregatedBuckets: true,
	}
	buckets, sessions, _, _, _, _, _, err := gatherAllUsageData(config, scan)
	if err != nil {
		return Result{}, fmt.Errorf("agents: scan failed: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	// gatherAllUsageData leaves the hostname blank; it is the caller's job to
	// decide what identifies this machine, and dedup keys depend on it.
	for index := range buckets {
		buckets[index].Hostname = config.Hostname
		buckets[index].TotalTokens = buckets[index].InputTokens +
			buckets[index].OutputTokens +
			buckets[index].CachedInputTokens +
			buckets[index].CacheCreationInputTokens +
			buckets[index].ReasoningOutputTokens
	}
	for index := range sessions {
		sessions[index].Hostname = config.Hostname
	}

	return Result{
		Hostname: config.Hostname,
		Buckets:  buckets,
		Sessions: dedupeSessionsBySourceHash(sessions),
	}, nil
}
