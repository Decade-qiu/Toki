package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePathsKeepsEverythingUnderTheDataDirectory(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv(DataDirEnv, dataDir)

	paths, err := ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{
		"UsageDir":              paths.UsageDir,
		"SettingsFile":          paths.SettingsFile,
		"SnapshotFile":          paths.SnapshotFile,
		"QuotaFile":             paths.QuotaFile,
		"ScanIndexFile":         paths.ScanIndexFile,
		"LogDir":                paths.LogDir,
		"CursorCredentialsFile": paths.CursorCredentialsFile,
		"CanonicalHostnameFile": paths.CanonicalHostnameFile,
		"AntigravityCacheFile":  paths.AntigravityCacheFile,
	} {
		if rel, err := filepath.Rel(dataDir, path); err != nil || rel == ".." || filepath.IsAbs(rel) {
			t.Fatalf("%s = %q escapes the data directory", name, path)
		}
	}
}

func TestEnsureDataDirectoriesCreatesPrivateDirectories(t *testing.T) {
	t.Setenv(DataDirEnv, filepath.Join(t.TempDir(), "nested"))

	paths, err := ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureDataDirectories(paths); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{paths.DataDir, paths.UsageDir, paths.LogDir} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("%s has mode %v, want 0700", dir, info.Mode().Perm())
		}
	}
}
