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

// gatherAllUsageData runs every parser and aggregates their output into a
// single slice of buckets and sessions. Hostname is filled in by the caller
// (Collect).
func gatherAllUsageData(cfg *Config, opts scanOptions) ([]BucketPayload, []SessionPayload, error) {

	jobs := []scanJob{
		{
			name: "claude-code",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.claude-code", func() (*ParseResult, error) {
					return ParseClaudeCodeWithOptions(cfg.ClaudeConfigDirs, opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		{
			name: ohMyClaudeCodeSource,
			run: func() scanJobResult {
				r, err := timedParseResult("parse.oh-my-claudecode", func() (*ParseResult, error) {
					return ParseOhMyClaudeCodeWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
	}
	jobs = append(jobs,
		scanJob{
			name: "codex",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.codex", func() (*ParseResult, error) {
					return ParseCodexDirsWithOptions(cfg.CodexConfigDirs, opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: grokBuildSource,
			run: func() scanJobResult {
				r, err := timedParseResult("parse.grok-build", func() (*ParseResult, error) {
					return ParseGrokBuildWithOptions(cfg.GrokBuildDirs, opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: "gemini-cli",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.gemini-cli", func() (*ParseResult, error) {
					return ParseGeminiCLIWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: "cursor-workspaces",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.cursor-workspaces", func() (*ParseResult, error) {
					return ParseCursorWorkspacesWithOptions(cfg.StateDBPath, opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: "cursor-hooks",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.cursor-hooks", func() (*ParseResult, error) {
					return ParseCursorHooksLogsWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: "opencode",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.opencode", func() (*ParseResult, error) {
					return ParseOpenCodeWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: kimiCodeSource,
			run: func() scanJobResult {
				r, err := timedParseResult("parse.kimi-code", func() (*ParseResult, error) {
					return ParseKimiCodeWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: "amp",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.amp", func() (*ParseResult, error) {
					return ParseAmpWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: "copilot",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.copilot", func() (*ParseResult, error) {
					return ParseCopilotWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: "openclaw",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.openclaw", func() (*ParseResult, error) {
					return ParseOpenClawWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: "claude-app",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.claude-app", func() (*ParseResult, error) {
					return ParseClaudeAppWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: "hermes-agent",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.hermes-agent", func() (*ParseResult, error) {
					return ParseHermesAgentWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: "antigravity",
			run: func() scanJobResult {
				results, err := timedParseResults("parse.antigravity", func() ([]*ParseResult, error) {
					// RPC uses FullScan to select historical conversations, independently
					// of whether local file parsers may reuse unchanged rows.
					hubOpts := opts
					hubOpts.FullScan = true
					return ParseAntigravityWithOptions(hubOpts)
				})
				return scanJobResult{results: results, err: err}
			},
		},
		scanJob{
			name: "antigravity-cli",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.antigravity-cli", func() (*ParseResult, error) {
					return ParseAntigravityCLIWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: "omp",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.omp", func() (*ParseResult, error) {
					return ParseOMPWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: piSource,
			run: func() scanJobResult {
				r, err := timedParseResult("parse.pi", func() (*ParseResult, error) {
					return ParsePiWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: droidSource,
			run: func() scanJobResult {
				r, err := timedParseResult("parse.droid", func() (*ParseResult, error) {
					return ParseDroidWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: "cowork-3p",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.cowork-3p", func() (*ParseResult, error) {
					return ParseCoworkWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: "zed",
			run: func() scanJobResult {
				r, err := timedParseResult("parse.zed", func() (*ParseResult, error) {
					return ParseZedWithOptions(opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
		scanJob{
			name: dshSource,
			run: func() scanJobResult {
				r, err := timedParseResult("parse.deepseek-harness", func() (*ParseResult, error) {
					return ParseDSHWithOptions(cfg.DSHDirs, opts)
				})
				return scanJobResult{result: r, err: err}
			},
		},
	)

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

func logf(format string, args ...interface{}) {
	log.Printf("[agents] "+format, args...)
}
