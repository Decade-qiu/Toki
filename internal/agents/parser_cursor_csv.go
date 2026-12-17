package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// Cursor's usage CSV, the one source whose history lives server side.

func ParseCursorWithOptions(stateDBPath string, opts scanOptions) (*ParseResult, error) {
	if opts.FullReportStore != nil && opts.FullScan {
		return parseCursorToFullReportStore(stateDBPath, opts)
	}
	cacheStarted := time.Now()
	cached, cacheOK := readCursorCacheInfo()
	cacheFields := []string{"hit=none"}
	if cacheOK {
		cacheFields = []string{
			"hit=1",
			fmt.Sprintf("age=%s", formatTimingDuration(cached.Age)),
			fmt.Sprintf("fresh=%t", cached.Age <= cursorCacheTTL()),
		}
	}
	logTiming("parse.cursor-cache", cacheStarted, cacheFields...)

	parseCached := func(reason string) (*ParseResult, bool) {
		if !cacheOK || cached.Age > cursorCacheMaxAge() {
			return nil, false
		}
		parseStarted := time.Now()
		entries := parseCursorCSV(cached.CSV)
		validCSV := isCursorUsageCSV(cached.CSV)
		logTiming("parse.cursor-csv-parse", parseStarted,
			"cache=1",
			"reason="+reason,
			fmt.Sprintf("entries=%d", len(entries)),
			fmt.Sprintf("valid=%t", validCSV),
			fmt.Sprintf("age=%s", formatTimingDuration(cached.Age)),
		)
		if validCSV {
			degraded := cached.Age > cursorCacheTTL()
			degradedReason := ""
			if degraded {
				degradedReason = fmt.Sprintf("cursor CSV served from stale cache (%s old, reason=%s)", formatTimingDuration(cached.Age), reason)
			}
			return &ParseResult{
				Entries:        dedupeTokenEntriesByKey(entries),
				Degraded:       degraded,
				DegradedReason: degradedReason,
			}, true
		}
		return nil, false
	}

	if cacheOK && cached.Age <= cursorCacheTTL() {
		if result, ok := parseCached("fresh"); ok {
			return result, nil
		}
	}

	cfg := &Config{StateDBPath: stateDBPath}
	tokenStarted := time.Now()
	token := resolveCursorToken(cfg)
	logTiming("parse.cursor-token", tokenStarted, fmt.Sprintf("available=%t", token != ""))
	if token == "" {
		if result, ok := parseCached("no_token"); ok {
			return result, nil
		}
		return &ParseResult{}, fmt.Errorf("%w: no CSV token or cached export", errCursorSourceUnavailable)
	}

	if cacheOK && cached.Age <= cursorCacheMaxAge() && !cursorCacheRefreshDue() {
		if result, ok := parseCached("refresh_recent"); ok {
			return result, nil
		}
	}

	fetchStarted := time.Now()
	csv, err := fetchCursorUsageCSV(token)
	fetchFields := []string{fmt.Sprintf("timeout=%s", formatTimingDuration(cursorFetchTimeout()))}
	if err != nil {
		fetchFields = append(fetchFields, "err=1")
		logTiming("parse.cursor-fetch", fetchStarted, fetchFields...)
		recordCursorFetchFailure(err)
		if result, ok := parseCached("fetch_failed"); ok {
			return result, nil
		}
		return &ParseResult{}, err
	}
	logTiming("parse.cursor-fetch", fetchStarted, append(fetchFields, fmt.Sprintf("bytes=%d", len(csv)))...)
	if csv == "" {
		err := fmt.Errorf("cursor CSV export returned empty response")
		recordCursorFetchFailure(err)
		if result, ok := parseCached("empty_fetch"); ok {
			return result, nil
		}
		return &ParseResult{}, fmt.Errorf("cursor CSV export returned empty response")
	}

	_ = writeCursorCache(csv)

	parseStarted := time.Now()
	entries := parseCursorCSV(csv)
	logTiming("parse.cursor-csv-parse", parseStarted, "cache=0", fmt.Sprintf("entries=%d", len(entries)))
	return &ParseResult{Entries: dedupeTokenEntriesByKey(entries)}, nil
}

func parseCursorToFullReportStore(stateDBPath string, opts scanOptions) (*ParseResult, error) {
	cacheStarted := time.Now()
	cached, cacheOK := readCursorCacheFileInfo()
	cacheFields := []string{"hit=none"}
	if cacheOK {
		cacheFields = []string{
			"hit=1",
			fmt.Sprintf("age=%s", formatTimingDuration(cached.Age)),
			fmt.Sprintf("fresh=%t", cached.Age <= cursorCacheTTL()),
		}
	}
	logTiming("parse.cursor-cache", cacheStarted, cacheFields...)

	parseCached := func(reason string) (*ParseResult, bool) {
		if !cacheOK || cached.Age > cursorCacheMaxAge() {
			return nil, false
		}
		degraded := cached.Age > cursorCacheTTL()
		degradedReason := ""
		if degraded {
			degradedReason = fmt.Sprintf("cursor CSV served from stale cache (%s old, reason=%s)", formatTimingDuration(cached.Age), reason)
		}
		result, err := parseCursorCSVFileToFullReportStore(cached.Path, opts, degraded, degradedReason)
		if err != nil {
			logf("  cursor-csv cache parse failed: %v", err)
			return nil, false
		}
		return result, true
	}

	if cacheOK && cached.Age <= cursorCacheTTL() {
		if result, ok := parseCached("fresh"); ok {
			return result, nil
		}
	}

	cfg := &Config{StateDBPath: stateDBPath}
	tokenStarted := time.Now()
	token := resolveCursorToken(cfg)
	logTiming("parse.cursor-token", tokenStarted, fmt.Sprintf("available=%t", token != ""))
	if token == "" {
		if result, ok := parseCached("no_token"); ok {
			return result, nil
		}
		return &ParseResult{}, fmt.Errorf("%w: no CSV token or cached export", errCursorSourceUnavailable)
	}

	if cacheOK && cached.Age <= cursorCacheMaxAge() && !cursorCacheRefreshDue() {
		if result, ok := parseCached("refresh_recent"); ok {
			return result, nil
		}
	}

	fetchStarted := time.Now()
	fetchFields := []string{fmt.Sprintf("timeout=%s", formatTimingDuration(cursorFetchTimeout()))}
	fetched, err := fetchCursorUsageCSVToCacheFile(token)
	if err != nil {
		fetchFields = append(fetchFields, "err=1")
		logTiming("parse.cursor-fetch", fetchStarted, fetchFields...)
		recordCursorFetchFailure(err)
		if result, ok := parseCached("fetch_failed"); ok {
			return result, nil
		}
		return &ParseResult{}, fmt.Errorf("cursor CSV export auth failed: %w", err)
	}
	logTiming("parse.cursor-fetch", fetchStarted, append(fetchFields, fmt.Sprintf("bytes=%d", cursorCacheFileSize(fetched.Path)))...)
	return parseCursorCSVFileToFullReportStore(fetched.Path, opts, false, "")
}

func cursorCacheFileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func parseCursorCSVFileToFullReportStore(path string, opts scanOptions, degraded bool, degradedReason string) (*ParseResult, error) {
	seenSources := map[string]bool{}
	file := scanFile{
		Path:                  path,
		FullReportSemanticKey: "cursor-csv",
		ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
			f, err := os.Open(path)
			if err != nil {
				return nil, err
			}
			defer f.Close()
			_, valid, err := parseCursorCSVReader(f, func(entry TokenEntry) error {
				seenSources[entry.Source] = true
				return sink.AddEntry(entry)
			})
			if err != nil {
				return nil, err
			}
			if !valid {
				return nil, fmt.Errorf("cursor CSV export returned invalid response")
			}
			return nil, nil
		},
	}
	result, err := parseSourceFilesToFullReportStore("cursor-csv", []scanFile{file}, opts)
	if err != nil {
		return nil, err
	}
	result.Degraded = degraded
	result.DegradedReason = degradedReason
	for source := range seenSources {
		result.fullReportSources = appendFullReportResultSource(result.fullReportSources, source)
	}
	if len(result.fullReportSources) == 0 {
		result.fullReportSources = appendFullReportResultSource(result.fullReportSources, "cursor")
	}
	return result, nil
}
