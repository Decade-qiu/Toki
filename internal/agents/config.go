package agents

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	Interval         time.Duration
	StateDBPath      string
	ClaudeConfigDirs []string
	CodexConfigDirs  []string
	GrokBuildDirs    []string
	DSHDirs          []string
	Hostname         string
	CanonicalHost    string // user-chosen stable hostname, persisted locally
}

func loadConfig(stateDir string) *Config {
	cfg := &Config{
		Interval: parseDuration(envOr("DECADE_COLLECTOR_INTERVAL", "30m"), 30*time.Minute),
	}

	cfg.StateDBPath = os.Getenv("CURSOR_STATE_DB")
	if cfg.StateDBPath == "" {
		cfg.StateDBPath = defaultStateDBPath()
	}

	cfg.ClaudeConfigDirs = parseClaudeDirs()
	cfg.CodexConfigDirs = parseCodexDirs()
	cfg.GrokBuildDirs = parseGrokBuildDirs()
	cfg.DSHDirs = parseDSHDirs()

	// Hostname resolution: prefer DECADE_COLLECTOR_HOSTNAME env, then locally persisted
	// canonical hostname, then os.Hostname().
	if envHost := os.Getenv("DECADE_COLLECTOR_HOSTNAME"); envHost != "" {
		cfg.Hostname = envHost
		cfg.CanonicalHost = envHost
	} else if canonical := loadCanonicalHostname(stateDir); canonical != "" {
		cfg.Hostname = canonical
		cfg.CanonicalHost = canonical
	} else {
		hostname, _ := os.Hostname()
		cfg.Hostname = hostname
	}

	return cfg
}

// parseClaudeDirs resolves which Claude config directories to scan.
// Default: ~/.claude. Override via DECADE_COLLECTOR_CLAUDE_DIRS
// (OS-list-separated, e.g. "/path/a:/path/b") or CLAUDE_CONFIG_DIR (single
// path, for parity with Claude Code's own env). DECADE_COLLECTOR_CLAUDE_DIRS wins if both
// are set; entries are deduplicated and stats from all dirs are merged.
func parseClaudeDirs() []string {
	var raw string
	if v := os.Getenv("DECADE_COLLECTOR_CLAUDE_DIRS"); v != "" {
		raw = v
	} else if v := os.Getenv("CLAUDE_CONFIG_DIR"); v != "" {
		raw = v
	}

	home, _ := os.UserHomeDir()
	fallback := []string{filepath.Join(home, ".claude")}
	// Claude Code v1.0.30+ also supports XDG config storage at ~/.config/claude.
	xdgDir := filepath.Join(home, ".config", "claude")
	if xdgHome := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdgHome != "" {
		xdgDir = filepath.Join(xdgHome, "claude")
	}
	if fileExists(xdgDir) {
		fallback = append(fallback, xdgDir)
	}
	return parsePathList(raw, fallback)
}

func parseDSHDirs() []string {
	var raw string
	if v := os.Getenv("DECADE_COLLECTOR_DSH_DIRS"); v != "" {
		raw = v
	} else if v := os.Getenv("DSH_HOME"); v != "" {
		raw = v
	}
	home, _ := os.UserHomeDir()
	return parsePathList(raw, defaultDSHDirs(home))
}

func defaultDSHDirs(home string) []string {
	if strings.TrimSpace(home) == "" {
		return nil
	}
	dir := filepath.Join(home, ".dsh")
	if fileExists(dir) {
		return []string{dir}
	}
	return nil
}

// parseCodexDirs resolves which Codex home directories to scan.
// Default: ~/.codex. Override via DECADE_COLLECTOR_CODEX_DIRS
// (OS-list-separated, e.g. "/path/a:/path/b") or CODEX_HOME (single path,
// for parity with Codex CLI). DECADE_COLLECTOR_CODEX_DIRS wins if both are set.
func parseCodexDirs() []string {
	var raw string
	if v := os.Getenv("DECADE_COLLECTOR_CODEX_DIRS"); v != "" {
		raw = v
	} else if v := os.Getenv("CODEX_HOME"); v != "" {
		raw = v
	}

	home, _ := os.UserHomeDir()
	return parsePathList(raw, []string{filepath.Join(home, ".codex")})
}

func parsePathList(raw string, fallback []string) []string {
	var dirs []string
	home, _ := os.UserHomeDir()
	if raw != "" {
		sep := string(os.PathListSeparator)
		for _, p := range strings.Split(raw, sep) {
			if p = strings.TrimSpace(p); p != "" {
				dirs = append(dirs, expandHomePath(p, home))
			}
		}
	}
	if len(dirs) == 0 {
		for _, p := range fallback {
			if p = strings.TrimSpace(p); p != "" {
				dirs = append(dirs, expandHomePath(p, home))
			}
		}
	}
	return appendPathList(nil, dirs...)
}

func expandHomePath(path, home string) string {
	if path == "~" {
		if home != "" {
			return home
		}
		return path
	}
	if strings.HasPrefix(path, "~/") {
		if home != "" {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func appendPathList(base []string, dirs ...string) []string {
	seen := make(map[string]bool, len(dirs))
	out := base[:0]
	for _, d := range base {
		if d = strings.TrimSpace(d); d != "" {
			seen[d] = true
			out = append(out, d)
		}
	}
	for _, d := range dirs {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}

func defaultStateDBPath() string {
	home, _ := os.UserHomeDir()
	root := cursorUserDataDir(home)
	if root == "" {
		return ""
	}
	return filepath.Join(root, "User", "globalStorage", "state.vscdb")
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func parseDuration(s string, fallback time.Duration) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		return fallback
	}
	return d
}

func canonicalHostnamePath(stateDir string) string {
	return statePathIn(stateDir, "canonical-hostname")
}

func loadCanonicalHostname(stateDir string) string {
	data, err := os.ReadFile(canonicalHostnamePath(stateDir))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
