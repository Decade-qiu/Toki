package agents

import (
	"os"
	"path/filepath"
)

// parser_cowork.go reads usage data from Cowork on third-party platforms
// (Claude Desktop "3P" mode). Its application-data directory is the official
// `Claude-3p` location
// (see https://claude.com/docs/third-party/claude-desktop/data-storage),
// distinct from the regular claude.ai desktop app dir (`Claude`) handled by
// parser_claude_app.go.
//
// Under the hood, Cowork runs Claude Code inside a sandbox VM, so each session's
// conversation is stored as standard Claude Code transcripts. The on-disk layout
// (confirmed via cli/scripts/probe_cowork_3p.sh) is:
//
//	<Claude-3p>/local-agent-mode-sessions/<workspace>/<sub>/local_<uuid>/.claude/projects/<proj>/<session>.jsonl
//
// Each assistant turn carries a normal Anthropic usage object
// ({"usage":{"input_tokens":…,"cache_creation_input_tokens":…,…}}) with an ISO
// timestamp — identical to the claude-code source. We therefore reuse the
// existing, well-tested transcript parser (parseClaudeTranscriptDirsWithOptions)
// by treating every per-session `.claude` directory as a Claude config dir. That
// gives correct token accounting, sub-agent exclusion, edit-line extraction, and
// dedup for free, and — because it only reads `projects/*.jsonl` — it naturally
// ignores the sibling audit.jsonl and summary `local_*.json` files, which carry
// duplicate usage blocks that would otherwise be double-counted.

const coworkSource = "cowork-3p"

// coworkSessionsSubdir is the session-history folder inside the Claude-3p
// application-data directory.
const coworkSessionsSubdir = "local-agent-mode-sessions"

// coworkAppDataDir returns the first existing Claude-3p application-data dir.
func coworkAppDataDir() (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	for _, dir := range coworkAppDataDirCandidates(home) {
		if fileExists(dir) {
			return dir, true
		}
	}
	return "", false
}

// coworkSessionsDir returns the local-agent-mode-sessions directory if present.
func coworkSessionsDir() (string, bool) {
	root, ok := coworkAppDataDir()
	if !ok {
		return "", false
	}
	dir := filepath.Join(root, coworkSessionsSubdir)
	if !fileExists(dir) {
		return "", false
	}
	return dir, true
}

// coworkConfigDirs walks local-agent-mode-sessions and returns every per-session
// `.claude` directory that contains a `projects` subdir — i.e. the Claude config
// dirs the transcript parser expects. Returns nil when none are found.
func coworkConfigDirs() []string {
	sessionsDir, ok := coworkSessionsDir()
	if !ok {
		return nil
	}

	var dirs []string
	seen := map[string]bool{}
	_ = filepath.Walk(sessionsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || !info.IsDir() {
			return nil
		}
		// We're looking for `.claude` dirs that hold a projects/ folder.
		if info.Name() != ".claude" {
			return nil
		}
		if !fileExists(filepath.Join(path, "projects")) {
			return filepath.SkipDir
		}
		if !seen[path] {
			seen[path] = true
			dirs = append(dirs, path)
		}
		// No transcripts live below a .claude dir's own subtree that we care
		// about beyond projects/, and recursing further risks re-matching
		// nested copies, so stop descending here.
		return filepath.SkipDir
	})
	return dirs
}

// ParseCoworkWithOptions is the options-aware variant, matching the shape of
// other transcript-backed sources (such as claude-code).
func ParseCoworkWithOptions(opts scanOptions) (*ParseResult, error) {
	configDirs := coworkConfigDirs()
	if len(configDirs) == 0 {
		return &ParseResult{}, nil
	}
	return parseClaudeTranscriptDirsWithOptions(configDirs, coworkSource, opts)
}
