// TokiCollector runs one job and exits. No menu bar, UI server or resident daemon.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/decade-app/decade/internal/analytics"
	"github.com/decade-app/decade/internal/application"
	"github.com/decade-app/decade/internal/config"
	"github.com/decade-app/decade/internal/engine"
	"github.com/decade-app/decade/internal/store/localfiles"
)

// The app uses exit codes only. Never pass source paths or provider errors to the UI.
const (
	success      = 0
	failed       = 1
	partial      = 2
	busy         = 3
	incompatible = 4
	backupFailed = 5
)

func main() {
	code := run(os.Args[1:])
	if code != success {
		fmt.Fprintln(os.Stderr, map[int]string{failed: "collection failed", partial: "partial snapshot", busy: "writer busy", incompatible: "unsupported or damaged data", backupFailed: "could not back up history"}[code])
	}
	os.Exit(code)
}

func run(args []string) int {
	if len(args) == 2 && args[0] == "report" {
		return report(args[1])
	}
	if len(args) != 1 {
		return failed
	}
	command := args[0]
	switch command {
	case "refresh", "scan", "rebuild", "snapshot":
	default:
		return failed
	}
	paths, err := config.ResolvePaths()
	if err != nil || config.EnsureDataDirectories(paths) != nil {
		return failed
	}
	lock, err := engine.Lock(paths)
	if errors.Is(err, engine.ErrBusy) {
		return busy
	}
	if err != nil {
		return failed
	}
	defer lock.Unlock()
	if !compatible(paths) {
		return incompatible
	}
	if err := backup(paths.DataDir); err != nil {
		return backupFailed
	}
	service, err := engine.New(paths)
	if err != nil {
		return failed
	}
	return collect(command, service)
}

func collect(command string, service *application.Service) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if command == "snapshot" {
		// Offline cache regeneration for diagnostics. No agent or provider refresh.
		if _, err := service.Snapshot(ctx); err != nil {
			return failed
		}
		return success
	}
	refresh := service.Refresh
	if command == "rebuild" {
		refresh = service.Rebuild
	}
	summary, refreshErr := refresh(ctx)
	// Refresh already persists the snapshot. Retry the write only on error
	// or when the CLI needs the actual JSON payload.
	if command == "refresh" && refreshErr == nil {
		return success
	}
	snapshot, err := service.Snapshot(ctx)
	if err != nil {
		return failed
	}
	if command != "refresh" {
		result := map[string]any{"refresh": summary, "snapshot": snapshot}
		if refreshErr != nil {
			result["error"] = refreshErr.Error()
		}
		if json.NewEncoder(os.Stdout).Encode(result) != nil {
			return failed
		}
	}
	if refreshErr != nil {
		return partial
	}
	return success
}

// Reports bypass provider setup, backups and snapshot writes entirely.
func report(input string) int {
	var query analytics.RangeQuery
	paths, err := config.ResolvePaths()
	if err != nil || json.Unmarshal([]byte(input), &query) != nil {
		return failed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	unlock, err := engine.ReadLock(ctx, paths)
	if err != nil {
		return busy
	}
	events, err := localfiles.ReadHistory(ctx, paths.UsageDir)
	unlock()
	if err != nil {
		return failed
	}
	if query.Rhythm != nil {
		hours, err := analytics.FilteredRhythm(events, query)
		if err != nil || json.NewEncoder(os.Stdout).Encode(hours) != nil {
			return failed
		}
		return success
	}
	result, err := analytics.Report(events, query)
	if err != nil || json.NewEncoder(os.Stdout).Encode(result) != nil {
		return failed
	}
	return success
}
