package agents

import (
	"path/filepath"
)

func applicationDataDir(root, applicationName string) string {
	if root == "" {
		return ""
	}
	return filepath.Join(root, applicationName)
}

func cursorUserDataDir(home string) string {
	dirs := currentHostDirectories(home)
	return applicationDataDir(dirs.ApplicationDataRoot, "Cursor")
}

func cursorWorkspaceStorageDir(home string) (string, bool) {
	root := cursorUserDataDir(home)
	if root == "" {
		return "", false
	}
	dir := filepath.Join(root, "User", "workspaceStorage")
	return dir, fileExists(dir)
}

func cursorLogsDir(home string) (string, bool) {
	root := cursorUserDataDir(home)
	if root == "" {
		return "", false
	}
	dir := filepath.Join(root, "logs")
	return dir, fileExists(dir)
}

func claudeAppDataDirCandidates(home string) []string {
	dirs := currentHostDirectories(home)
	if dir := applicationDataDir(dirs.ApplicationDataRoot, "Claude"); dir != "" {
		return []string{dir}
	}
	return nil
}

// coworkAppDataDirCandidates returns the candidate application-data directories
// for Cowork on third-party platforms (Claude Desktop "3P" mode). This is the
// official `Claude-3p` directory documented at
// https://claude.com/docs/third-party/claude-desktop/data-storage, kept distinct
// from the regular claude.ai desktop dir (`Claude`) so the two never collide.
// Conversation history lives under `<dir>/local-agent-mode-sessions/`.
func coworkAppDataDirCandidates(home string) []string {
	roots := currentHostDirectories(home)
	localDir := applicationDataDir(roots.LocalApplicationDataRoot, "Claude-3p")
	roamingDir := applicationDataDir(roots.ApplicationDataRoot, "Claude-3p")

	var dirs []string
	if localDir != "" {
		dirs = append(dirs, localDir)
	}
	if roamingDir != "" && roamingDir != localDir {
		dirs = append(dirs, roamingDir)
	}
	return dirs
}
