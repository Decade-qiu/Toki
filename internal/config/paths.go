package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const DataDirEnv = "DECADE_DATA_DIR"

type Paths struct {
	DataDir                 string
	UsageDir                string
	SettingsFile            string
	SnapshotFile            string
	QuotaFile               string
	ScanIndexFile           string
	LogDir                  string
	CursorCredentialsFile   string
	ProviderCredentialsFile string
	CanonicalHostnameFile   string
	AntigravityCacheFile    string
}

func ResolvePaths() (Paths, error) {
	dataDir := strings.TrimSpace(os.Getenv(DataDirEnv))
	if dataDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Paths{}, fmt.Errorf("resolve home directory: %w", err)
		}
		dataDir = filepath.Join(home, "Library", "Application Support", "Decade")
	}

	dataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return Paths{}, fmt.Errorf("resolve data directory: %w", err)
	}

	return Paths{
		DataDir:                 dataDir,
		UsageDir:                filepath.Join(dataDir, "usage"),
		SettingsFile:            filepath.Join(dataDir, "settings.json"),
		SnapshotFile:            filepath.Join(dataDir, "snapshot-cache.json"),
		QuotaFile:               filepath.Join(dataDir, "quota-cache.json"),
		ScanIndexFile:           filepath.Join(dataDir, "scan-index.json"),
		LogDir:                  filepath.Join(dataDir, "logs"),
		CursorCredentialsFile:   filepath.Join(dataDir, "cursor-credentials.json"),
		ProviderCredentialsFile: filepath.Join(dataDir, "provider-credentials.json"),
		CanonicalHostnameFile:   filepath.Join(dataDir, "collector", "canonical-hostname"),
		AntigravityCacheFile:    filepath.Join(dataDir, "collector", "antigravity-gm-cache.json"),
	}, nil
}

func EnsureDataDirectories(paths Paths) error {
	for _, dir := range []string{paths.DataDir, paths.UsageDir, paths.LogDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create data directory %s: %w", dir, err)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("secure data directory %s: %w", dir, err)
		}
	}
	return nil
}
