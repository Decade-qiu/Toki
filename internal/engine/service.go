// Package engine assembles the data services used by TokiCollector.
package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/application"
	"github.com/decade-app/decade/internal/collector"
	"github.com/decade-app/decade/internal/collector/sources"
	"github.com/decade-app/decade/internal/config"
	"github.com/decade-app/decade/internal/pricing"
	"github.com/decade-app/decade/internal/providers"
	"github.com/decade-app/decade/internal/store/localfiles"
	"github.com/gofrs/flock"
)

var ErrBusy = errors.New("another Toki writer owns the data directory")

func Lock(paths config.Paths) (*flock.Flock, error) {
	lock := flock.New(filepath.Join(paths.DataDir, ".toki-writer.lock"))
	ok, err := lock.TryLock()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrBusy
	}
	return lock, nil
}

func New(paths config.Paths) (*application.Service, error) {
	if overridePath := strings.TrimSpace(os.Getenv("DECADE_PRICING_OVERRIDES")); overridePath != "" {
		if err := pricing.LoadOverrides(overridePath); err != nil {
			return nil, fmt.Errorf("load pricing overrides: %w", err)
		}
	} else if paths.DataDir != "" {
		if err := pricing.LoadOverrides(filepath.Join(paths.DataDir, "pricing-overrides.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("load pricing overrides: %w", err)
		}
	}
	store, err := localfiles.New(paths.UsageDir)
	if err != nil {
		return nil, err
	}
	scanner, err := collector.NewScanner(
		sources.NewAgentLogs(paths.DataDir),
	)
	if err != nil {
		return nil, err
	}
	creds := providers.NewCredentialStore(paths.ProviderCredentialsFile)
	codexProvider, err := providers.NewCodex()
	if err != nil {
		return nil, err
	}
	grokProvider, err := providers.NewGrok(creds)
	if err != nil {
		return nil, err
	}
	kimiProvider, err := providers.NewKimiCode()
	if err != nil {
		return nil, err
	}
	cursorProvider, err := providers.NewCursorWithStore(creds, paths.CursorCredentialsFile)
	if err != nil {
		return nil, err
	}
	copilotProvider, err := providers.NewCopilot(creds)
	if err != nil {
		return nil, err
	}
	zedProvider, err := providers.NewZed(creds)
	if err != nil {
		return nil, err
	}
	openRouterProvider, err := providers.NewOpenRouter(creds)
	if err != nil {
		return nil, err
	}
	zaiProvider, err := providers.NewZAI(creds)
	if err != nil {
		return nil, err
	}
	traeProvider, err := providers.NewTrae(creds)
	if err != nil {
		return nil, err
	}
	workBuddyProvider, err := providers.NewWorkBuddy(creds)
	if err != nil {
		return nil, err
	}
	quotaManager, err := providers.NewManager(
		paths.QuotaFile,
		providers.NewClaude(creds),
		codexProvider,
		grokProvider,
		providers.NewAntiGravity(),
		cursorProvider,
		kimiProvider,
		copilotProvider,
		providers.NewWindsurf(creds),
		zedProvider,
		openRouterProvider,
		zaiProvider,
		traeProvider,
		workBuddyProvider,
	)
	if err != nil {
		return nil, err
	}
	service := application.NewService(scanner, store, quotaManager, paths.SnapshotFile)
	return service, nil
}

// ReadLock never creates a file in an imported, read-only data directory.
func ReadLock(ctx context.Context, paths config.Paths) (func(), error) {
	lock := flock.New(filepath.Join(paths.DataDir, ".toki-writer.lock"), flock.SetFlag(os.O_RDONLY))
	ok, err := lock.TryRLockContext(ctx, 75*time.Millisecond)
	if errors.Is(err, os.ErrNotExist) {
		return func() {}, nil
	}
	if !ok || err != nil {
		return nil, ErrBusy
	}
	return func() { _ = lock.Unlock() }, nil
}
