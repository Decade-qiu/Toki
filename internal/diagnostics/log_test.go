package diagnostics

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/decade-app/decade/internal/analytics"
	"github.com/decade-app/decade/internal/domain"
)

func TestSanitizationNeverLeaksPathsTokensOrRawMessages(t *testing.T) {
	t.Parallel()
	rawErr := &os.PathError{
		Op:   "open",
		Path: "/Users/alice/secret-project/sk-ant-oat01-supersecret",
		Err:  os.ErrPermission,
	}
	summary := analytics.RefreshSummary{
		Sources: []analytics.RefreshSourceSummary{
			{
				Source: "agent-logs",
				Error:  "open /Users/alice/.claude/secret.jsonl: permission denied (Bearer tok_999)",
			},
		},
		Providers: []analytics.RefreshProviderSummary{
			{Provider: "claude-code", Status: "error", Stale: true},
			{Provider: "codex", Status: "ok"},
			{Provider: "openrouter", Status: "error"},
		},
	}
	cards := []domain.QuotaCard{
		{Provider: "claude-code", Detail: "Claude quota API returned HTTP 429 for token sk-secret-123"},
		{Provider: "openrouter", Detail: "OpenRouter auth expired at https://openrouter.ai/api?key=abc"},
	}

	line := Format(Entry{
		Time:      time.Date(2026, 12, 24, 10, 30, 0, 0, time.UTC),
		Command:   "refresh",
		Exit:      ExitName(2),
		Stage:     "refresh",
		Reason:    ClassifyError(rawErr),
		Sources:   SummarizeSources(summary.Sources),
		Providers: SummarizeProviders(summary.Providers, cards),
	})

	for _, forbidden := range []string{"/Users", "alice", "secret", "sk-ant", "tok_999", "https://", "Bearer", "abc"} {
		if strings.Contains(line, forbidden) {
			t.Fatalf("sanitized log line leaked %q: %s", forbidden, line)
		}
	}
	for _, want := range []string{
		"2026-12-24T10:30:00Z",
		"cmd=refresh",
		"exit=partial",
		"reason=permission_denied",
		"sources=[agent-logs:permission_denied]",
		"claude-code:error_stale:http_429",
		"openrouter:error:auth_error",
	} {
		if !strings.Contains(line, want) {
			t.Fatalf("line missing %q: %s", want, line)
		}
	}
	if strings.Contains(line, "codex") {
		t.Fatalf("healthy provider codex should not be logged: %s", line)
	}
}

func TestClassifyErrorVariants(t *testing.T) {
	t.Parallel()
	cases := []struct {
		err  error
		want string
	}{
		{context.Canceled, "canceled"},
		{context.DeadlineExceeded, "timeout"},
		{errors.New("quota API returned HTTP 503"), "http_503"},
		{errors.New("decode JSON payload failed"), "parse_error"},
		{errors.New("sqlite database is locked"), "db_error"},
	}
	for _, tc := range cases {
		if got := ClassifyError(tc.err); got != tc.want {
			t.Errorf("ClassifyError(%q) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestAppendRotatesBySizeAndSetsPermissions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	entry := Entry{
		Time:    time.Date(2026, 12, 24, 10, 30, 0, 0, time.UTC),
		Command: "refresh",
		Exit:    "failed",
		Stage:   "snapshot",
		Reason:  "io_error",
	}

	// Small maxBytes forces rotation after the first line.
	const limit int64 = 80
	for range 3 {
		if err := Append(dir, entry, limit); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}

	activePath := filepath.Join(dir, LogFileName)
	backupPath := activePath + ".1"
	activeInfo, err := os.Stat(activePath)
	if err != nil {
		t.Fatalf("stat active log: %v", err)
	}
	if activeInfo.Mode().Perm() != 0o600 {
		t.Fatalf("active log perm = %o, want 0600", activeInfo.Mode().Perm())
	}
	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("expected rotated backup log %s: %v", backupPath, err)
	}
}

func TestReadCachedQuotaCardsReadsCardsField(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "quota-cache.json")
	raw := `{"schema_version":1,"cards":[{"provider":"codex","status":"error","detail":"HTTP 429"}]}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	cards := ReadCachedQuotaCards(path)
	if len(cards) != 1 || cards[0].Provider != "codex" || cards[0].Detail != "HTTP 429" {
		t.Fatalf("ReadCachedQuotaCards = %+v", cards)
	}
}
