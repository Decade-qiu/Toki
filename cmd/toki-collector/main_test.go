package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/decade-app/decade/internal/analytics"
	"github.com/decade-app/decade/internal/application"
	"github.com/decade-app/decade/internal/collector"
	"github.com/decade-app/decade/internal/config"
	"github.com/decade-app/decade/internal/diagnostics"
	"github.com/decade-app/decade/internal/domain"
	"github.com/decade-app/decade/internal/engine"
	"github.com/decade-app/decade/internal/store/localfiles"
)

func fixture(t *testing.T) config.Paths {
	t.Helper()
	t.Setenv(config.DataDirEnv, t.TempDir())
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	if err := config.EnsureDataDirectories(paths); err != nil {
		t.Fatal(err)
	}
	return paths
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestFirstWrite(t *testing.T) {
	p := fixture(t)
	write(t, p.SettingsFile, `{"schema_version":14,"unknown":true}`)
	write(t, p.CursorCredentialsFile, "private")
	lock, err := engine.Lock(p)
	if err != nil {
		t.Fatal(err)
	}
	if got := run([]string{"refresh"}); got != busy {
		t.Fatalf("concurrent: %d", got)
	}
	if err := lock.Unlock(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if got := run([]string{"snapshot"}); got != success {
			t.Fatalf("offline snapshot: %d", got)
		}
		write(t, p.SettingsFile, "{}")
	}
	backupDir := filepath.Join(p.DataDir, "pre-native-v1")
	data, err := os.ReadFile(filepath.Join(backupDir, "settings.json"))
	if err != nil || string(data) != `{"schema_version":14,"unknown":true}` {
		t.Fatalf("backup: %s %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(backupDir, "cursor-credentials.json")); !os.IsNotExist(err) {
		t.Fatal("credentials copied")
	}
	write(t, p.SnapshotFile, `{"schema_version":999}`)
	if got := run([]string{"refresh"}); got != incompatible {
		t.Fatalf("future: %d", got)
	}
}

func TestFailedBackupStopsWrite(t *testing.T) {
	p := fixture(t)
	write(t, filepath.Join(p.DataDir, "pre-native-v1"), "blocked")
	if got := run([]string{"snapshot"}); got != backupFailed {
		t.Fatalf("backup: %d", got)
	}
	if _, err := os.Stat(p.SnapshotFile); !os.IsNotExist(err) {
		t.Fatal("wrote snapshot before backup")
	}
}

type fakeSource struct{ err error }

func (s *fakeSource) ID() string         { return "codex" }
func (s *fakeSource) FullSnapshot() bool { return true }
func (s *fakeSource) Scan(context.Context) ([]domain.UsageEvent, error) {
	return []domain.UsageEvent{{Source: s.ID(), EventID: "codex:1", Model: "gpt", Timestamp: time.Now(), InputTokens: 45}}, s.err
}

func TestPartialPreservesUsage(t *testing.T) {
	p := fixture(t)
	source := &fakeSource{}
	scanner, err := collector.NewScanner(source)
	if err != nil {
		t.Fatal(err)
	}
	store, err := localfiles.New(p.UsageDir)
	if err != nil {
		t.Fatal(err)
	}
	svc := application.NewService(scanner, store, nil, p.SnapshotFile)
	if got := collect("refresh", svc); got != success {
		t.Fatalf("refresh: %d", got)
	}
	source.err = errors.New("offline")
	if got := collect("refresh", svc); got != partial {
		t.Fatalf("partial: %d", got)
	}
	data, err := os.ReadFile(p.SnapshotFile)
	var snap analytics.Snapshot
	if err != nil || json.Unmarshal(data, &snap) != nil || snap.SchemaVersion != 2 || len(snap.Sources) != 1 {
		t.Fatal("history lost")
	}
}

type fakeHostSource struct {
	host   string
	events []domain.UsageEvent
}

func (s *fakeHostSource) ID() string         { return "agent-logs" }
func (s *fakeHostSource) FullSnapshot() bool { return true }
func (s *fakeHostSource) Hostname() string   { return s.host }
func (s *fakeHostSource) Scan(context.Context) ([]domain.UsageEvent, error) {
	return s.events, nil
}
func (s *fakeHostSource) ScanFresh(context.Context) ([]domain.UsageEvent, error) {
	return s.events, nil
}

func TestRebuildPreservesForeignHostHistory(t *testing.T) {
	p := fixture(t)
	store, err := localfiles.New(p.UsageDir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	mar := time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC)
	dec := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	if err := store.Merge(ctx, []domain.UsageEvent{
		{EventID: "foreign:1", Hostname: "OTHER-MAC", Source: "cursor", Model: "claude-sonnet-4-5", Project: "app", Timestamp: mar, InputTokens: 5000},
		{EventID: "local:stale", Hostname: "THIS-MAC", Source: "codex", Model: "gpt-5", Project: "app", Timestamp: dec, InputTokens: 9999},
	}); err != nil {
		t.Fatal(err)
	}

	source := &fakeHostSource{
		host: "THIS-MAC",
		events: []domain.UsageEvent{
			{EventID: "local:fresh", Hostname: "THIS-MAC", Source: "codex", Model: "gpt-5", Project: "app", Timestamp: dec, InputTokens: 1234},
		},
	}
	scanner, err := collector.NewScanner(source)
	if err != nil {
		t.Fatal(err)
	}
	svc := application.NewService(scanner, store, nil, p.SnapshotFile)
	if got := collect("rebuild", svc); got != success {
		t.Fatalf("rebuild exit code = %d, want %d", got, success)
	}

	got, err := store.ReadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]domain.UsageEvent, len(got))
	for _, ev := range got {
		byID[ev.EventID] = ev
	}
	if len(byID) != 2 || byID["foreign:1"].InputTokens != 5000 || byID["local:fresh"].InputTokens != 1234 {
		t.Fatalf("unexpected events after rebuild: %#v", byID)
	}
}

func TestPartialLogsSanitizedDiagnosticAndReportNeverWritesLogs(t *testing.T) {
	p := fixture(t)
	source := &fakeSource{err: errors.New("open /Users/private/token-sk-123: permission denied")}
	scanner, err := collector.NewScanner(source)
	if err != nil {
		t.Fatal(err)
	}
	store, err := localfiles.New(p.UsageDir)
	if err != nil {
		t.Fatal(err)
	}
	svc := application.NewService(scanner, store, nil, p.SnapshotFile)
	if got := collectWithDiagnostics("refresh", svc, p); got != partial {
		t.Fatalf("partial exit = %d, want %d", got, partial)
	}
	raw, err := os.ReadFile(filepath.Join(p.LogDir, diagnostics.LogFileName))
	if err != nil {
		t.Fatalf("expected diagnostics log: %v", err)
	}
	line := string(raw)
	if !strings.Contains(line, "cmd=refresh exit=partial") || !strings.Contains(line, "codex:permission_denied") {
		t.Fatalf("unexpected diagnostic log line: %s", line)
	}
	if strings.Contains(line, "/Users/private") || strings.Contains(line, "sk-123") {
		t.Fatalf("diagnostic log leaked sensitive text: %s", line)
	}

	// Read-only report failure must never create or touch logs/.
	roDir := t.TempDir()
	t.Setenv(config.DataDirEnv, roDir)
	if got := report("not-json"); got != failed {
		t.Fatalf("bad report exit = %d, want %d", got, failed)
	}
	if _, err := os.Stat(filepath.Join(roDir, "logs")); !os.IsNotExist(err) {
		t.Fatalf("report must not create logs directory, stat err = %v", err)
	}
}
