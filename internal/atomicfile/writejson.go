package atomicfile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	defaultDirMode     os.FileMode = 0o700
	defaultFileMode    os.FileMode = 0o600
	defaultTempPattern             = ".atomic-*.tmp"
)

// WriteJSONOptions controls how WriteJSON encodes and persists a value.
type WriteJSONOptions struct {
	// DirMode is used when creating missing parent directories.
	DirMode os.FileMode
	// FileMode is applied to the temporary file before it replaces the target.
	FileMode os.FileMode
	// TempPattern is passed to os.CreateTemp inside the target directory.
	TempPattern string
	// EscapeHTML mirrors json.Encoder.SetEscapeHTML.
	EscapeHTML bool
	// SyncDir fsyncs the parent directory after the rename so the new
	// directory entry itself survives a crash.
	SyncDir bool
}

// WriteJSONOption mutates WriteJSONOptions.
type WriteJSONOption func(*WriteJSONOptions)

// WithTempPattern sets the os.CreateTemp pattern for the temporary file.
func WithTempPattern(pattern string) WriteJSONOption {
	return func(o *WriteJSONOptions) { o.TempPattern = pattern }
}

// WithSyncDir enables (or disables) an fsync of the parent directory after
// the atomic replace.
func WithSyncDir(enabled bool) WriteJSONOption {
	return func(o *WriteJSONOptions) { o.SyncDir = enabled }
}

// WithEscapeHTML toggles HTML escaping in the JSON encoder (default false).
func WithEscapeHTML(enabled bool) WriteJSONOption {
	return func(o *WriteJSONOptions) { o.EscapeHTML = enabled }
}

// WithFileMode overrides the permission bits of the written file.
func WithFileMode(mode os.FileMode) WriteJSONOption {
	return func(o *WriteJSONOptions) { o.FileMode = mode }
}

// WithDirMode overrides the permission bits used for created parent
// directories.
func WithDirMode(mode os.FileMode) WriteJSONOption {
	return func(o *WriteJSONOptions) { o.DirMode = mode }
}

// WriteJSON encodes value as JSON into a temporary file next to path, fsyncs
// it, and atomically replaces path. On any failure the previous content of
// path is left untouched and the temporary file is removed.
func WriteJSON(path string, value any, opts ...WriteJSONOption) (err error) {
	options := WriteJSONOptions{
		DirMode:     defaultDirMode,
		FileMode:    defaultFileMode,
		TempPattern: defaultTempPattern,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, options.DirMode); err != nil {
		return fmt.Errorf("atomicfile: create directory %q: %w", dir, err)
	}
	temp, err := os.CreateTemp(dir, options.TempPattern)
	if err != nil {
		return fmt.Errorf("atomicfile: create temp file in %q: %w", dir, err)
	}
	tempPath := temp.Name()
	closed := false
	committed := false
	defer func() {
		if !closed {
			_ = temp.Close()
		}
		if !committed {
			_ = os.Remove(tempPath)
		}
	}()

	if err := temp.Chmod(options.FileMode); err != nil {
		return fmt.Errorf("atomicfile: chmod %q: %w", tempPath, err)
	}
	encoder := json.NewEncoder(temp)
	encoder.SetEscapeHTML(options.EscapeHTML)
	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("atomicfile: encode %q: %w", path, err)
	}
	if err := temp.Sync(); err != nil {
		return fmt.Errorf("atomicfile: sync %q: %w", tempPath, err)
	}
	closed = true
	if err := temp.Close(); err != nil {
		return fmt.Errorf("atomicfile: close %q: %w", tempPath, err)
	}
	if err := Replace(tempPath, path); err != nil {
		return err
	}
	committed = true
	if options.SyncDir {
		if err := SyncDir(dir); err != nil {
			return err
		}
	}
	return nil
}

// SyncDir fsyncs a directory so that recent entry changes (create, rename,
// remove) are durable.
func SyncDir(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("atomicfile: open directory %q: %w", path, err)
	}
	defer func() { _ = dir.Close() }()
	if err := dir.Sync(); err != nil {
		return fmt.Errorf("atomicfile: sync directory %q: %w", path, err)
	}
	return nil
}
