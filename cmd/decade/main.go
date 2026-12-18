package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/decade-app/decade/internal/application"
	"github.com/decade-app/decade/internal/collector"
	"github.com/decade-app/decade/internal/collector/sources"
	"github.com/decade-app/decade/internal/config"
	"github.com/decade-app/decade/internal/menubar"
	"github.com/decade-app/decade/internal/platform/macos"
	"github.com/decade-app/decade/internal/providers"
	"github.com/decade-app/decade/internal/server"
	"github.com/decade-app/decade/internal/store/localfiles"
	"github.com/decade-app/decade/ui"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Printf("decade: %v", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "--check", "--test-cycle", "--render":
			if code := macos.GeminiDiagnostic(); code != 0 {
				return fmt.Errorf("Gemini proxy diagnostic failed (%d)", code)
			}
			return nil
		case "--start", "--background", "--diagnose":
			// Support proxy launch and diagnostic flags for local scripts.
			for _, arg := range args {
				if arg != "--start" && arg != "--background" && arg != "--diagnose" {
					return fmt.Errorf("unknown Gemini proxy option %q", arg)
				}
			}
			args = nil
		}
	}
	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}
	if err := config.EnsureDataDirectories(paths); err != nil {
		return err
	}
	store, err := localfiles.New(paths.UsageDir)
	if err != nil {
		return err
	}
	scanner, err := collector.NewScanner(
		sources.NewAgentLogs(paths.DataDir),
	)
	if err != nil {
		return err
	}
	codexProvider, err := providers.NewCodex()
	if err != nil {
		return err
	}
	cursorProvider, err := providers.NewCursor(paths.CursorCredentialsFile)
	if err != nil {
		return err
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
		return err
	}
	service := application.NewService(scanner, store, quotaManager, paths.SnapshotFile)
	settingsStore, err := menubar.NewSettingsStore(paths.SettingsFile)
	if err != nil {
		return err
	}

	command := "menubar"
	if len(args) > 0 {
		command = args[0]
	}
	switch command {
	case "menubar":
		return runMenubar(service, settingsStore)
	case "scan":
		return runScan(service, false)
	case "rebuild":
		return runScan(service, true)
	case "serve":
		return runServer(service, settingsStore)
	default:
		return fmt.Errorf("unknown command %q; expected menubar, scan, rebuild, or serve", command)
	}
}

func runScan(service *application.Service, rebuild bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	refresh := service.Refresh
	if rebuild {
		refresh = service.Rebuild
	}
	summary, refreshErr := refresh(ctx)
	snapshot, snapshotErr := service.Snapshot(ctx)
	output := struct {
		Refresh  any    `json:"refresh"`
		Snapshot any    `json:"snapshot"`
		Error    string `json:"error,omitempty"`
	}{
		Refresh:  summary,
		Snapshot: snapshot,
	}
	if refreshErr != nil {
		output.Error = refreshErr.Error()
	}
	if snapshotErr != nil {
		return snapshotErr
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(output); err != nil {
		return err
	}
	return refreshErr
}

func runServer(service *application.Service, settingsStore *menubar.SettingsStore) error {
	instance, err := server.Start(service, settingsStore)
	if err != nil {
		return err
	}
	defer stopServer(instance)
	fmt.Println(instance.BootstrapURL())
	go refreshWithTimeout(service)
	waitForSignal()
	return nil
}

func runMenubar(service *application.Service, settingsStore *menubar.SettingsStore) error {
	instance, err := server.Start(service, settingsStore)
	if err != nil {
		return err
	}
	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			stopServer(instance)
		})
	}
	refreshIntervalChanged := make(chan struct{}, 1)
	done := make(chan struct{})
	defer close(done)
	go refreshWithTimeout(service)
	go autoRefresh(service, settingsStore, refreshIntervalChanged, done)
	cookieName, cookieValue := instance.SessionCookie()
	iconSource, _ := ui.Asset("toki-template.png")
	currentSettings := settingsStore.Get()
	instance.SetQuitHandler(macos.Quit)
	instance.SetSettingsObserver(func(settings menubar.Settings) {
		macos.ApplySettings(
			instance.PopoverURL(),
			settings.String("surface_mode", "popover"),
			settings.Bool("popover_hotkey_enabled", false),
			settings.String("popover_hotkey", "Cmd+Shift+K"),
		)
		select {
		case refreshIntervalChanged <- struct{}{}:
		default:
		}
		if snapshot, err := service.Snapshot(context.Background()); err == nil {
			macos.SetTitle(menubar.Build(snapshot, settings, "").Title.Text)
		}
	})
	// Normal termination should also remove the redirect rules we own.
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	go func() {
		select {
		case <-ctx.Done():
			macos.Quit()
		case <-done:
		}
	}()
	err = macos.Run(macos.Options{
		PopoverURL:    instance.PopoverURL(),
		CookieName:    cookieName,
		CookieValue:   cookieValue,
		IconSource:    iconSource,
		SurfaceMode:   currentSettings.String("surface_mode", "popover"),
		HotkeyEnabled: currentSettings.Bool("popover_hotkey_enabled", false),
		Hotkey:        currentSettings.String("popover_hotkey", "Cmd+Shift+K"),
		Title: func() string {
			snapshot, err := service.Snapshot(context.Background())
			if err != nil {
				return ""
			}
			return menubar.Build(snapshot, settingsStore.Get(), "").Title.Text
		},
		ShowOnLaunch: os.Getenv("DECADE_SHOW_ON_LAUNCH") == "1",
		Refresh: func(ctx context.Context) error {
			_, err := service.Refresh(ctx)
			return err
		},
		OnQuit: stop,
	})
	stop()
	return err
}

func refreshWithTimeout(service *application.Service) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if _, err := service.Refresh(ctx); err != nil {
		log.Printf("decade: initial refresh completed with issues: %v", err)
	}
}

func autoRefreshInterval(settingsStore *menubar.SettingsStore) time.Duration {
	seconds := settingsStore.Get().Int("refresh_seconds", 300)
	if seconds < 30 {
		seconds = 30
	}
	if seconds > 86400 {
		seconds = 86400
	}
	return time.Duration(seconds) * time.Second
}

func autoRefresh(service *application.Service, settingsStore *menubar.SettingsStore, changed <-chan struct{}, done <-chan struct{}) {
	interval := autoRefreshInterval(settingsStore)
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for {
		select {
		case <-done:
			return
		case <-changed:
			next := autoRefreshInterval(settingsStore)
			if next == interval {
				continue
			}
			interval = next
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(interval)
		case <-timer.C:
			refreshWithTimeout(service)
			if snapshot, err := service.Snapshot(context.Background()); err == nil {
				macos.SetTitle(menubar.Build(snapshot, settingsStore.Get(), "").Title.Text)
			}
			interval = autoRefreshInterval(settingsStore)
			timer.Reset(interval)
		}
	}
}

func waitForSignal() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	<-signals
	signal.Stop(signals)
}

func stopServer(instance *server.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = instance.Stop(ctx)
}
