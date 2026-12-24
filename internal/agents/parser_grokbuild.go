package agents

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// grokBuildSource is the DedupKey namespace and TokenEntry.Source tag for all
// Grok Build usage. It is also the scan-job name in gatherAllUsageData.
const grokBuildSource = "grok-build"

// ParseGrokBuildWithOptions parses Grok Build usage from an explicit list of
// config dirs. An empty/nil list returns an empty result (no fallback to the
// default dirs), matching ParseRelayWithOptions / ParseOrcaDirsWithOptions so
// callers can opt out of scanning by passing [].
func ParseGrokBuildWithOptions(grokBuildDirs []string, opts scanOptions) (*ParseResult, error) {
	if len(grokBuildDirs) == 0 {
		return &ParseResult{}, nil
	}

	var files []scanFile
	for _, dir := range grokBuildDirs {
		files = append(files, grokBuildAgentHostFiles(dir)...)
	}

	if len(files) == 0 {
		return &ParseResult{}, nil
	}

	result, err := parseSourceFilesWithCache(grokBuildSource, files, opts)
	if result != nil {
		result.Entries = dedupeTokenEntriesByKey(result.Entries)
		if len(result.Events) > 0 {
			result.Sessions = ExtractSessions(result.Events, grokBuildSource)
		}
	}
	return result, err
}

// parseGrokBuildDirs resolves which Grok Build directories to scan.
// Default: ~/.grok (the confirmed Grok Build data root). Override via
// DECADE_COLLECTOR_GROKBUILD_DIRS (OS-list-separated, e.g. "/path/a:/path/b") or
// GROK_BUILD_DIR (single path). DECADE_COLLECTOR_GROKBUILD_DIRS wins if both are set.
func parseGrokBuildDirs() []string {
	var raw string
	if v := os.Getenv("DECADE_COLLECTOR_GROKBUILD_DIRS"); v != "" {
		raw = v
	} else if v := os.Getenv("GROK_BUILD_DIR"); v != "" {
		raw = v
	}

	home, _ := os.UserHomeDir()
	return parsePathList(raw, defaultGrokBuildDirs(home))
}

// defaultGrokBuildDirs returns the candidate Grok Build config dirs for home.
// Only dirs that actually exist are returned, so a machine without Grok Build
// gets an empty list and ParseGrokBuild short-circuits to an empty result.
func defaultGrokBuildDirs(home string) []string {
	if strings.TrimSpace(home) == "" {
		return nil
	}
	candidates := []string{
		filepath.Join(home, ".grok"),
	}
	var dirs []string
	for _, d := range candidates {
		if fileExists(d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// firstNonZeroTime returns the first non-zero time value, or the zero time.
func firstNonZeroTime(values ...time.Time) time.Time {
	for _, v := range values {
		if !v.IsZero() {
			return v
		}
	}
	return time.Time{}
}

// grokBuildParseTime parses an ISO/RFC3339 timestamp string. Returns the zero
// time when the string cannot be parsed.
func grokBuildParseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC()
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC()
	}
	return time.Time{}
}
