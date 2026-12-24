package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/decade-app/decade/internal/config"
)

func TestLockPreventsConcurrentWriters(t *testing.T) {
	t.Parallel()
	paths := config.Paths{DataDir: t.TempDir()}

	first, err := Lock(paths)
	if err != nil {
		t.Fatalf("first Lock: %v", err)
	}
	if _, err := Lock(paths); !errors.Is(err, ErrBusy) {
		t.Fatalf("second Lock err = %v, want ErrBusy", err)
	}
	if err := first.Unlock(); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	second, err := Lock(paths)
	if err != nil {
		t.Fatalf("Lock after unlock: %v", err)
	}
	_ = second.Unlock()
}

func TestReadLockDoesNotCreateLockFileInReadOnlyDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	paths := config.Paths{DataDir: dir}
	unlock, err := ReadLock(context.Background(), paths)
	if err != nil {
		t.Fatalf("ReadLock on missing lockfile in read-only dir: %v", err)
	}
	unlock()

	if _, err := os.Stat(filepath.Join(dir, ".toki-writer.lock")); !os.IsNotExist(err) {
		t.Fatalf("ReadLock must not create .toki-writer.lock, stat err = %v", err)
	}
}

func TestReadLockWaitsAndRespectsWriterLock(t *testing.T) {
	t.Parallel()
	paths := config.Paths{DataDir: t.TempDir()}

	writer, err := Lock(paths)
	if err != nil {
		t.Fatalf("Lock: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	if _, err := ReadLock(ctx, paths); !errors.Is(err, ErrBusy) {
		t.Fatalf("ReadLock while writer holds lock = %v, want ErrBusy", err)
	}
	if err := writer.Unlock(); err != nil {
		t.Fatalf("Unlock: %v", err)
	}

	unlock, err := ReadLock(context.Background(), paths)
	if err != nil {
		t.Fatalf("ReadLock after writer unlock: %v", err)
	}
	unlock()
}

func TestNewValidatesPricingOverrides(t *testing.T) {
	t.Setenv("DECADE_PRICING_OVERRIDES", "")
	dir := t.TempDir()
	paths := config.Paths{
		DataDir:                 dir,
		UsageDir:                filepath.Join(dir, "usage"),
		QuotaFile:               filepath.Join(dir, "quota-cache.json"),
		SnapshotFile:            filepath.Join(dir, "snapshot-cache.json"),
		CursorCredentialsFile:   filepath.Join(dir, "cursor.json"),
		ProviderCredentialsFile: filepath.Join(dir, "providers.json"),
	}
	if _, err := New(paths); err != nil {
		t.Fatalf("New without pricing-overrides.json should succeed, got: %v", err)
	}

	// Malformed default pricing-overrides.json must surface an error.
	overridePath := filepath.Join(dir, "pricing-overrides.json")
	if err := os.WriteFile(overridePath, []byte(`{bad json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(paths); err == nil {
		t.Fatal("expected New to fail on malformed pricing-overrides.json")
	}
	_ = os.Remove(overridePath)

	// Missing explicit DECADE_PRICING_OVERRIDES path must surface an error.
	t.Setenv("DECADE_PRICING_OVERRIDES", filepath.Join(dir, "does-not-exist.json"))
	if _, err := New(paths); err == nil {
		t.Fatal("expected New to fail when explicit DECADE_PRICING_OVERRIDES is missing")
	}
}
