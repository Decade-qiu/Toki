package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/decade-app/decade/internal/config"
	"github.com/decade-app/decade/internal/domain"
)

func compatible(paths config.Paths) bool {
	for path, max := range map[string]int{paths.SettingsFile: 14, paths.QuotaFile: domain.QuotaCacheSchemaVersion, paths.SnapshotFile: 2} {
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var header struct {
			Version int `json:"schema_version"`
		}
		if err != nil || json.Unmarshal(data, &header) != nil || header.Version > max {
			return false
		}
	}
	return true
}

// Only the writer owning the lock can publish a first-run backup. Never copy
// credentials, logs or external symlink targets. Missing files are normal.
func backup(root string) error {
	dest := filepath.Join(root, "pre-native-v1")
	if info, err := os.Lstat(dest); err == nil {
		if !info.IsDir() {
			return fs.ErrInvalid
		}
		_, err = os.Stat(filepath.Join(dest, ".complete"))
		return err
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	temp, err := os.MkdirTemp(root, ".pre-native-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(temp) }()
	for _, name := range []string{"usage", "collector", "settings.json", "quota-cache.json", "snapshot-cache.json", "scan-index.json"} {
		src, dst := filepath.Join(root, name), filepath.Join(temp, name)
		info, err := os.Lstat(src)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		switch {
		case info.IsDir():
			if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
				return err
			}
		case info.Mode().IsRegular():
			data, err := os.ReadFile(src)
			if err != nil {
				return err
			}
			if err := os.WriteFile(dst, data, 0600); err != nil {
				return err
			}
		default:
			return fs.ErrInvalid
		}
	}
	if err := os.WriteFile(filepath.Join(temp, ".complete"), nil, 0600); err != nil {
		return err
	}
	return os.Rename(temp, dest)
}
