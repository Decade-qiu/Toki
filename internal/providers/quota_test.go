package providers

import (
	"testing"
	"time"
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
