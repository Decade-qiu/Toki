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
	"github.com/decade-app/decade/internal/diagnostics"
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
		_, _ = fmt.Fprintln(os.Stderr, map[int]string{failed: "collection failed", partial: "partial snapshot", busy: "writer busy", incompatible: "unsupported or damaged data", backupFailed: "could not back up history"}[code])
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
	defer func() { _ = lock.Unlock() }()
	if !compatible(paths) {
		recordDiagnostic(paths.LogDir, diagnostics.Entry{
			Command: command,
			Exit:    diagnostics.ExitName(incompatible),
			Stage:   "compat",
		})
		return incompatible
	}
	if err := backup(paths.DataDir); err != nil {
		recordDiagnostic(paths.LogDir, diagnostics.Entry{
			Command: command,
			Exit:    diagnostics.ExitName(backupFailed),
			Stage:   "backup",
			Reason:  diagnostics.ClassifyError(err),
		})
		return backupFailed
	}
	service, err := engine.New(paths)
	if err != nil {
		recordDiagnostic(paths.LogDir, diagnostics.Entry{
			Command: command,
			Exit:    diagnostics.ExitName(failed),
			Stage:   "engine",
			Reason:  diagnostics.ClassifyError(err),
		})
		return failed
	}
	return collectWithDiagnostics(command, service, paths)
}

func collect(command string, service *application.Service) int {
	return collectWithDiagnostics(command, service, config.Paths{})
}

func collectWithDiagnostics(command string, service *application.Service, paths config.Paths) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if command == "snapshot" {
		// Offline cache regeneration for diagnostics. No agent or provider refresh.
		if _, err := service.Snapshot(ctx); err != nil {
			recordDiagnostic(paths.LogDir, diagnostics.Entry{
				Command: command,
				Exit:    diagnostics.ExitName(failed),
				Stage:   "snapshot",
				Reason:  diagnostics.ClassifyError(err),
			})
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
		if diagnostics.HasDegradedProviders(summary.Providers) {
			cards := diagnostics.ReadCachedQuotaCards(paths.QuotaFile)
			recordDiagnostic(paths.LogDir, diagnostics.Entry{
				Command:   command,
				Exit:      diagnostics.ExitName(success),
				Stage:     "providers",
				Providers: diagnostics.SummarizeProviders(summary.Providers, cards),
			})
		}
		return success
	}
	snapshot, err := service.Snapshot(ctx)
	if err != nil {
		recordDiagnostic(paths.LogDir, diagnostics.Entry{
			Command:   command,
			Exit:      diagnostics.ExitName(failed),
			Stage:     "snapshot",
			Reason:    diagnostics.ClassifyError(err),
			Sources:   diagnostics.SummarizeSources(summary.Sources),
			Providers: diagnostics.SummarizeProviders(summary.Providers, diagnostics.ReadCachedQuotaCards(paths.QuotaFile)),
		})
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
		recordDiagnostic(paths.LogDir, diagnostics.Entry{
			Command:   command,
			Exit:      diagnostics.ExitName(partial),
			Stage:     "refresh",
			Reason:    diagnostics.ClassifyError(refreshErr),
			Sources:   diagnostics.SummarizeSources(summary.Sources),
			Providers: diagnostics.SummarizeProviders(summary.Providers, snapshot.Quotas),
		})
		return partial
	}
	if diagnostics.HasDegradedProviders(summary.Providers) {
		recordDiagnostic(paths.LogDir, diagnostics.Entry{
			Command:   command,
			Exit:      diagnostics.ExitName(success),
			Stage:     "providers",
			Providers: diagnostics.SummarizeProviders(summary.Providers, snapshot.Quotas),
		})
	}
	return success
}

func recordDiagnostic(logDir string, entry diagnostics.Entry) {
	if logDir == "" {
		return
	}
	_ = diagnostics.Append(logDir, entry, diagnostics.MaxLogBytes)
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
