package agents

import (
	"fmt"
	"log"
	"time"
)

func hasParseResultData(r *ParseResult) bool {
	return r != nil && (len(r.Entries) > 0 || len(r.Buckets) > 0 || len(r.Events) > 0 || len(r.Sessions) > 0)
}

// dedupeSessionsBySourceHash collapses SessionPayloads that share the same
// session uniqueness key (hostname, source, session_hash). First payload wins:
// the alternative (merge counters) would risk double-counting message totals
// when two parsers emit overlapping events for the same session.
func dedupeSessionsBySourceHash(sessions []SessionPayload) []SessionPayload {
	if len(sessions) == 0 {
		return sessions
	}
	seen := make(map[string]bool, len(sessions))
	out := sessions[:0]
	for _, session := range sessions {
		key := session.Hostname + "\x00" + session.Source + "\x00" + session.SessionHash
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, session)
	}
	return out
}

func sessionsFromResult(r *ParseResult, source string) []SessionPayload {
	if r == nil {
		return nil
	}
	if r.Sessions != nil {
		return r.Sessions
	}
	return ExtractSessions(r.Events, source)
}

// gatherAllUsageData runs every registered parser and aggregates their output
// into a single slice of buckets and sessions. Hostname is filled in by the
// caller (Collect).
func gatherAllUsageData(cfg *Config, opts scanOptions) ([]BucketPayload, []SessionPayload, error) {
	return gatherUsageDataWithParsers(cfg, opts, defaultSourceParsers())
}

// gatherUsageDataWithParsers builds scan jobs from the supplied parsers, runs
// them with bounded concurrency, and aggregates their outputs. Tests can inject
// a subset of parsers to exercise orchestration without scanning every source.
func gatherUsageDataWithParsers(cfg *Config, opts scanOptions, parsers []sourceParser) ([]BucketPayload, []SessionPayload, error) {
	jobs := buildScanJobs(cfg, opts, parsers)
	concurrency := scanConcurrency()
	scanStarted := time.Now()
	aggregator := newUsageScanAggregator(jobs)
	if err := runScanJobsStreamingWithContext(
		contextForScan(opts),
		jobs,
		concurrency,
		aggregator.consume,
	); err != nil {
		return nil, nil, err
	}
	logTiming("scan_jobs", scanStarted, fmt.Sprintf("jobs=%d", len(jobs)), fmt.Sprintf("concurrency=%d", concurrency))
	aggregate, err := aggregator.finish()
	if err != nil {
		return nil, nil, err
	}
	return aggregate.buckets, aggregate.sessions, aggregate.gatherErr
}

func buildScanJobs(cfg *Config, opts scanOptions, parsers []sourceParser) []scanJob {
	jobs := make([]scanJob, 0, len(parsers))
	for _, parser := range parsers {
		jobs = append(jobs, parser.toScanJob(cfg, opts))
	}
	return jobs
}

func logf(format string, args ...interface{}) {
	log.Printf("[agents] "+format, args...)
}
