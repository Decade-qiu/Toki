package agents

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// statePathIn resolves a collector-owned file inside stateDir. When stateDir is
// empty (for example, in unit tests that call an individual parser directly
// without going through Collect), it falls back to the default collector data
// directory.
func statePathIn(stateDir, name string) string {
	if root := strings.TrimSpace(stateDir); root != "" {
		return filepath.Join(root, name)
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return name
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "Decade", "collector", name)
	}
	return filepath.Join(home, ".local", "share", "decade", "collector", name)
}
