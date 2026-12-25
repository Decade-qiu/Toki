package agents

import "fmt"

// sourceParser describes one local agent log parser registered for collection.
// Single-result and multi-result parsers share the same Run signature so
// registration and test injection use one uniform descriptor.
type sourceParser struct {
	Name        string
	MetricName  string
	MultiResult bool
	Run         func(cfg *Config, opts scanOptions) ([]*ParseResult, error)
}

func singleSourceParser(name string, run func(cfg *Config, opts scanOptions) (*ParseResult, error)) sourceParser {
	return sourceParser{
		Name:       name,
		MetricName: "parse." + name,
		Run: func(cfg *Config, opts scanOptions) ([]*ParseResult, error) {
			if run == nil {
				return nil, fmt.Errorf("parser %q has nil Run func", name)
			}
			res, err := run(cfg, opts)
			if res == nil {
				return nil, err
			}
			return []*ParseResult{res}, err
		},
	}
}

func multiSourceParser(name string, run func(cfg *Config, opts scanOptions) ([]*ParseResult, error)) sourceParser {
	return sourceParser{
		Name:        name,
		MetricName:  "parse." + name,
		MultiResult: true,
		Run:         run,
	}
}

func (p sourceParser) metricName() string {
	if p.MetricName != "" {
		return p.MetricName
	}
	return "parse." + p.Name
}

func (p sourceParser) toScanJob(cfg *Config, opts scanOptions) scanJob {
	stage := p.metricName()
	if p.Run == nil {
		return scanJob{
			name: p.Name,
			run: func() scanJobResult {
				return scanJobResult{err: fmt.Errorf("parser %q has nil Run func", p.Name)}
			},
		}
	}
	if p.MultiResult {
		return scanJob{
			name: p.Name,
			run: func() scanJobResult {
				results, err := timedParseResults(stage, func() ([]*ParseResult, error) {
					return p.Run(cfg, opts)
				})
				return scanJobResult{results: results, err: err}
			},
		}
	}
	return scanJob{
		name: p.Name,
		run: func() scanJobResult {
			result, err := timedParseResult(stage, func() (*ParseResult, error) {
				results, err := p.Run(cfg, opts)
				if len(results) == 0 {
					return nil, err
				}
				return results[0], err
			})
			return scanJobResult{result: result, err: err}
		},
	}
}

// registeredSourceParsers declares every local agent log parser in default
// scan scheduling order.
var registeredSourceParsers = []sourceParser{
	singleSourceParser("claude-code", func(cfg *Config, opts scanOptions) (*ParseResult, error) {
		return ParseClaudeCodeWithOptions(cfg.ClaudeConfigDirs, opts)
	}),
	singleSourceParser(ohMyClaudeCodeSource, func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseOhMyClaudeCodeWithOptions(opts)
	}),
	singleSourceParser("codex", func(cfg *Config, opts scanOptions) (*ParseResult, error) {
		return ParseCodexDirsWithOptions(cfg.CodexConfigDirs, opts)
	}),
	singleSourceParser(grokBuildSource, func(cfg *Config, opts scanOptions) (*ParseResult, error) {
		return ParseGrokBuildWithOptions(cfg.GrokBuildDirs, opts)
	}),
	singleSourceParser("gemini-cli", func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseGeminiCLIWithOptions(opts)
	}),
	singleSourceParser("cursor-workspaces", func(cfg *Config, opts scanOptions) (*ParseResult, error) {
		return ParseCursorWorkspacesWithOptions(cfg.StateDBPath, opts)
	}),
	singleSourceParser("cursor-hooks", func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseCursorHooksLogsWithOptions(opts)
	}),
	singleSourceParser(openCodeSource, func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseOpenCodeWithOptions(opts)
	}),
	singleSourceParser(kimiCodeSource, func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseKimiCodeWithOptions(opts)
	}),
	singleSourceParser("amp", func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseAmpWithOptions(opts)
	}),
	singleSourceParser("copilot", func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseCopilotWithOptions(opts)
	}),
	singleSourceParser("openclaw", func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseOpenClawWithOptions(opts)
	}),
	singleSourceParser("claude-app", func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseClaudeAppWithOptions(opts)
	}),
	singleSourceParser("hermes-agent", func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseHermesAgentWithOptions(opts)
	}),
	multiSourceParser("antigravity", func(_ *Config, opts scanOptions) ([]*ParseResult, error) {
		// RPC uses FullScan to select historical conversations, independently
		// of whether local file parsers may reuse unchanged rows.
		hubOpts := opts
		hubOpts.FullScan = true
		return ParseAntigravityWithOptions(hubOpts)
	}),
	singleSourceParser("antigravity-cli", func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseAntigravityCLIWithOptions(opts)
	}),
	singleSourceParser("omp", func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseOMPWithOptions(opts)
	}),
	singleSourceParser(piSource, func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParsePiWithOptions(opts)
	}),
	singleSourceParser(droidSource, func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseDroidWithOptions(opts)
	}),
	singleSourceParser(coworkSource, func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseCoworkWithOptions(opts)
	}),
	singleSourceParser("zed", func(_ *Config, opts scanOptions) (*ParseResult, error) {
		return ParseZedWithOptions(opts)
	}),
	singleSourceParser(dshSource, func(cfg *Config, opts scanOptions) (*ParseResult, error) {
		return ParseDSHWithOptions(cfg.DSHDirs, opts)
	}),
}

// defaultSourceParsers returns a fresh slice of all registered source parsers.
func defaultSourceParsers() []sourceParser {
	return append([]sourceParser(nil), registeredSourceParsers...)
}
