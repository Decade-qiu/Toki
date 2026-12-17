package server

import (
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"github.com/decade-app/decade/internal/analytics"
)

type fakeBackend struct{}

func (fakeBackend) Snapshot(context.Context) (analytics.Snapshot, error) {
	return analytics.Snapshot{
		SchemaVersion: analytics.SnapshotSchemaVersion,
		GeneratedAt:   time.Now().UTC(),
		Periods:       map[string]analytics.PeriodStats{},
	}, nil
}

func (fakeBackend) Refresh(context.Context) (analytics.RefreshSummary, error) {
	return analytics.RefreshSummary{}, nil
}

func TestServerRequiresBootstrapSession(t *testing.T) {
	t.Parallel()
	instance, err := Start(fakeBackend{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = instance.Stop(ctx)
	})

	response, err := http.Get(instance.BaseURL() + "/")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", response.StatusCode)
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 3 * time.Second}
	response, err = client.Get(instance.BootstrapURL())
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "<title>Toki Menu Bar</title>") {
		t.Fatalf("bootstrap response status=%d body=%q", response.StatusCode, string(body))
	}

	request, err := http.NewRequest(http.MethodPost, instance.BaseURL()+"/api/refresh", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err = client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("refresh status = %d", response.StatusCode)
	}
}
