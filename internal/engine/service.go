// Package engine assembles the data services used by TokiCollector.
package engine

import (
	"errors"
	"path/filepath"

	"github.com/decade-app/decade/internal/application"
	"github.com/decade-app/decade/internal/collector"
	"github.com/decade-app/decade/internal/collector/sources"
	"github.com/decade-app/decade/internal/config"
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
	codexProvider, err := providers.NewCodex()
	if err != nil {
		return nil, err
	}
	cursorProvider, err := providers.NewCursor(paths.CursorCredentialsFile)
	if err != nil {
		return nil, err
	}
	quotaManager, err := providers.NewManager(
		paths.QuotaFile,
		providers.NewClaude(),
		codexProvider,
		providers.NewGrok(),
		providers.NewAntiGravity(),
		cursorProvider,
		providers.NewKimiCode(),
	)
	if err != nil {
		return nil, err
	}
	service := application.NewService(scanner, store, quotaManager, paths.SnapshotFile)
	return service, nil
}
