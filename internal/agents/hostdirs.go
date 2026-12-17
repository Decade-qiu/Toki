package agents

import (
	"os"
	"path/filepath"
	"runtime"
)

// hostDirectories contains only platform-level application-data roots.
// Product-specific subdirectories remain owned by their callers so this module
// does not become a catch-all registry of application paths.
type hostDirectories struct {
	ApplicationDataRoot      string
	LocalApplicationDataRoot string
}

// resolveHostDirectories is the pure resolver behind currentHostDirectories.
// layoutOS selects the directory layout; filepath formatting remains native to
// the current build. The production adapter always passes runtime.GOOS.
// Environment values are explicit so selection and fallback contracts can be
// tested without reading a developer's real profile.
func resolveHostDirectories(layoutOS, home, roamingAppData, localAppData string) hostDirectories {
	switch layoutOS {
	case "darwin":
		if home == "" {
			return hostDirectories{}
		}
		root := filepath.Join(home, "Library", "Application Support")
		return hostDirectories{ApplicationDataRoot: root, LocalApplicationDataRoot: root}
	case "linux":
		if home == "" {
			return hostDirectories{}
		}
		root := filepath.Join(home, ".config")
		return hostDirectories{ApplicationDataRoot: root, LocalApplicationDataRoot: root}
	case "windows":
		if roamingAppData == "" && home != "" {
			roamingAppData = filepath.Join(home, "AppData", "Roaming")
		}
		if localAppData == "" && home != "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		return hostDirectories{
			ApplicationDataRoot:      roamingAppData,
			LocalApplicationDataRoot: localAppData,
		}
	default:
		return hostDirectories{}
	}
}

func currentHostDirectories(home string) hostDirectories {
	return resolveHostDirectories(
		runtime.GOOS,
		home,
		os.Getenv("APPDATA"),
		os.Getenv("LOCALAPPDATA"),
	)
}
