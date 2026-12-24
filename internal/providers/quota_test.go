package providers

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

func TestCodexQuotaWindowsUsesDurationSemantics(t *testing.T) {
	t.Parallel()
	response := &codexUsageResponse{}
	response.RateLimit.PrimaryWindow = &codexUsageWindow{
		UsedPercent:        25,
		LimitWindowSeconds: 7 * 24 * 60 * 60,
	}
	response.RateLimit.SecondaryWindow = &codexUsageWindow{
		UsedPercent:        50,
		LimitWindowSeconds: 5 * 60 * 60,
	}
	quotas := codexQuotaWindows(response, time.Now())
	if len(quotas) != 2 {
		t.Fatalf("got %d quota windows", len(quotas))
	}
	if quotas[0].Key != "seven_day" || quotas[1].Key != "five_hour" {
		t.Fatalf("quota order/keys = %#v", quotas)
	}
	if quotas[0].RemainingPercent != 75 || quotas[1].RemainingPercent != 50 {
		t.Fatalf("quota percentages = %#v", quotas)
	}
}

func TestQuotaPercentsDerivesMissingSide(t *testing.T) {
	t.Parallel()
	used := 37.0
	gotUsed, gotRemaining, ok := quotaPercents(&used, nil)
	if !ok || gotUsed != 37 || gotRemaining != 63 {
		t.Fatalf("quotaPercents = %v, %v, %v", gotUsed, gotRemaining, ok)
	}
}

func TestKimiCodeAndAntiGravityPropagateContext(t *testing.T) {
	home := t.TempDir()
	t.Setenv("KIMI_HOME", home)
	credDir := filepath.Join(home, "credentials")
	if err := os.MkdirAll(credDir, 0o700); err != nil {
		t.Fatal(err)
	}
	credJSON := `{"access_token":"tok-1","expires_at":4102444800}`
	if err := os.WriteFile(filepath.Join(credDir, kimiCodeCredentialName), []byte(credJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var kimiSeenErr error
	kimiRes := LoadKimiCodePlanWithContext(ctx, time.Now(), true, func(reqCtx context.Context, _ string) (*kimiCodeUsagesResponse, error) {
		kimiSeenErr = reqCtx.Err()
		return nil, reqCtx.Err()
	})
	if !errors.Is(kimiSeenErr, context.Canceled) || !errors.Is(kimiRes.Err, context.Canceled) {
		t.Fatalf("KimiCode did not propagate canceled context: seen=%v res.Err=%v", kimiSeenErr, kimiRes.Err)
	}

	var agSeenErr error
	_ = LoadAntigravityPlanWithContext(ctx, time.Now(), AntigravityPlanOptions{}, func(reqCtx context.Context) (*antigravityUserStatusResponse, error) {
		agSeenErr = reqCtx.Err()
		return nil, reqCtx.Err()
	})
	if !errors.Is(agSeenErr, context.Canceled) {
		t.Fatalf("AntiGravity did not propagate canceled context: seen=%v", agSeenErr)
	}
}

func TestNewGrokAndNewKimiCodeConstructClients(t *testing.T) {
	t.Parallel()
	grok, err := NewGrok()
	if err != nil || grok == nil || grok.client == nil {
		t.Fatalf("NewGrok = (%v, %v)", grok, err)
	}
	kimi, err := NewKimiCode()
	if err != nil || kimi == nil || kimi.client == nil {
		t.Fatalf("NewKimiCode = (%v, %v)", kimi, err)
	}
}

type staticQuotaProvider struct {
	id   string
	card domain.QuotaCard
}

func (p staticQuotaProvider) ID() string { return p.id }
func (p staticQuotaProvider) Fetch(context.Context, time.Time) (domain.QuotaCard, error) {
	return p.card, nil
}

func TestManagerRecordsSaveErrorWithoutLosingMemoryCards(t *testing.T) {
	t.Parallel()
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	cachePath := filepath.Join(blocker, "quota-cache.json")
	mgr, err := NewManager(cachePath, staticQuotaProvider{
		id:   "test-provider",
		card: domain.QuotaCard{Provider: "test-provider", Status: domain.QuotaStatusAvailable},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	// Replace the missing parent directory with a regular file so save() fails deterministically.
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	cards := mgr.Refresh(context.Background())
	if len(cards) != 1 || cards[0].Provider != "test-provider" {
		t.Fatalf("unexpected cards: %+v", cards)
	}
	if mgr.LastSaveError() == nil {
		t.Fatal("expected LastSaveError() to report cache persistence failure")
	}
}
