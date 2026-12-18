package providers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAntigravityFetchesDaemonQuotaWithoutLegacyPreflight(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Codeium-Csrf-Token") != "test-token" {
			http.Error(w, "missing token", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case antigravityLanguageServerPath + "/RetrieveUserQuotaSummary":
			fmt.Fprint(w, `{"response":{"groups":[
				{"displayName":"Gemini Models","buckets":[
					{"bucketId":"gemini-weekly","window":"weekly","remainingFraction":0.42,"resetTime":"2026-12-15T07:58:23Z"},
					{"bucketId":"gemini-5h","window":"5h","disabled":true,"resetTime":"2026-12-10T15:00:00Z"}
				]},
				{"displayName":"Claude and GPT models","buckets":[
					{"bucketId":"3p-weekly","window":"weekly","resetTime":"2026-12-14T06:00:00Z"},
					{"bucketId":"3p-5h","window":"5h","remainingFraction":1}
				]}
			]}}`)
		case antigravityLanguageServerPath + "/GetUserStatus":
			fmt.Fprint(w, `{"userStatus":{"planName":"Example","quotas":[{"key":"legacy","remainingPercent":91}]}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	result := LoadAntigravityPlanWithOptions(now, AntigravityPlanOptions{
		ManualBaseURL: server.URL, ManualCSRFToken: "test-token",
	}, nil)
	card := result.Card
	if card.Status != PlanStatusSupported || card.Plan != "Example" || card.SourceState != PlanSourceStateConfirmed {
		t.Fatalf("unexpected card: %+v", card)
	}
	if len(card.Quotas) != 3 {
		t.Fatalf("expected three enabled buckets, got %+v", card.Quotas)
	}
	gemini, exhausted, unused := card.Quotas[0], card.Quotas[1], card.Quotas[2]
	if gemini.Key != "gemini-weekly" || gemini.Label != "Gemini 7d" || gemini.RemainingPercent != 42 || gemini.ResetsAt != "2026-12-15T07:58:23Z" {
		t.Errorf("unexpected weekly quota: %+v", gemini)
	}
	if exhausted.Key != "3p-weekly" || exhausted.RemainingPercent != 0 || exhausted.UsedPercent != 100 {
		t.Errorf("omitted Proto3 zero was not handled: %+v", exhausted)
	}
	if unused.Key != "3p-5h" || unused.RemainingPercent != 100 || unused.ResetsAt != "" {
		t.Errorf("quota without a reset time was lost: %+v", unused)
	}
}

func TestAntigravityFallsBackToLegacyQuota(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != antigravityLanguageServerPath+"/GetUserStatus" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"userStatus":{"quotas":[{"key":"gemini_flash","remainingPercent":91}]}}`)
	}))
	defer server.Close()

	card := LoadAntigravityPlanWithOptions(time.Now(), AntigravityPlanOptions{ManualBaseURL: server.URL}, nil).Card
	if card.Status != PlanStatusSupported || len(card.Quotas) != 1 ||
		card.Quotas[0].Key != PlanQuotaGeminiFlash || card.Quotas[0].RemainingPercent != 91 {
		t.Fatalf("legacy quota was lost: %+v", card)
	}
}

func TestAntigravityDaemonDiscoveryRequiresLiveListener(t *testing.T) {
	dir := t.TempDir()
	for _, entry := range []struct {
		pid, port int
		mode      os.FileMode
	}{
		{100, 9410, 0o600}, // The running desktop app owns this port.
		{100, 9411, 0o600}, // Stale descriptor for a port it no longer owns.
		{101, 9412, 0o600}, // A process owned by another user.
		{102, 9413, 0o644}, // A descriptor readable by other users.
	} {
		raw := fmt.Appendf(nil, `{"pid":%d,"httpsPort":%d,"csrfToken":"test-token"}`, entry.pid, entry.port)
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("hub_%d.json", entry.port)), raw, entry.mode); err != nil {
			t.Fatal(err)
		}
	}
	uid := os.Getuid()
	processList := fmt.Sprintf("%d 100 /Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone\n"+
		"%d 101 /Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone\n"+
		"%d 102 /Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone", uid, uid+1, uid)
	candidates := antigravityDaemonConnections(context.Background(), dir, processList, uid, func(_ context.Context, pid int) []int {
		if pid == 100 {
			return []int{9410}
		}
		t.Errorf("looked up an ineligible process: %d", pid)
		return nil
	})
	if len(candidates) != 1 || candidates[0].Port != 9410 || !candidates[0].HTTPSOnly {
		t.Fatal("did not discover exactly the verified HTTPS listener")
	}
}

func TestAntigravityDaemonDiscoverySupportsHTTPOnlyAndDualPorts(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"hub_51361.json": `{"pid":200,"httpsPort":0,"httpPort":51361,"csrfToken":"http-only-token"}`,
		"hub_51362.json": `{"pid":200,"httpsPort":0,"httpPort":51362,"csrfToken":"stale-http-token"}`,
		"hub_51370.json": `{"pid":201,"httpsPort":51370,"httpPort":51371,"csrfToken":"dual-token"}`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	uid := os.Getuid()
	processList := fmt.Sprintf("%d 200 /Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone\n"+
		"%d 201 /Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone", uid, uid)
	candidates := antigravityDaemonConnections(context.Background(), dir, processList, uid, func(_ context.Context, pid int) []int {
		switch pid {
		case 200:
			return []int{51361}
		case 201:
			return []int{51370, 51371}
		default:
			return nil
		}
	})
	if len(candidates) != 3 {
		t.Fatalf("expected 3 verified candidates, got %+v", candidates)
	}
	if candidates[0].Port != 51361 || !candidates[0].HTTPOnly || candidates[0].HTTPSOnly || candidates[0].CSRFToken != "http-only-token" {
		t.Fatalf("unexpected HTTP-only candidate: %+v", candidates[0])
	}
	if candidates[1].Port != 51370 || !candidates[1].HTTPSOnly || candidates[1].HTTPOnly {
		t.Fatalf("expected HTTPS candidate first for dual-port descriptor, got %+v", candidates[1])
	}
	if candidates[2].Port != 51371 || !candidates[2].HTTPOnly || candidates[2].HTTPSOnly {
		t.Fatalf("expected HTTP fallback candidate second for dual-port descriptor, got %+v", candidates[2])
	}
}
