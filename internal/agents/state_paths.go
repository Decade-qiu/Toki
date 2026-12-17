package agents

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// The collector used to be a separate binary and learned where to put its
// files from a dozen environment variables the parent process set before
// spawning it. In-process there is no environment to hand over, so the caller
// passes the paths in Options and they land here.
//
// These are process-wide because the parsers reach for them from deep inside
// the scan rather than threading a config value through every call. Collect
// serializes on collectMu so a second caller cannot swap the paths mid-scan.
var (
	collectMu sync.Mutex

	statePaths struct {
		root              string
		cursorCache       string
		cursorCredentials string
	}
)

func applyOptions(opts Options) {
	statePaths.root = opts.StateDir
	statePaths.cursorCache = opts.CursorCachePath
	statePaths.cursorCredentials = opts.CursorCredentialsPath
}

// statePath resolves a collector-owned file inside the directory the caller
// nominated. The fallback only matters for a test that calls a parser without
// going through Collect.
func statePath(name string) string {
	if statePaths.root != "" {
		return filepath.Join(statePaths.root, name)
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
