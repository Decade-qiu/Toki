package security

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAllowlistTransportRejectsUnknownHostAndPlainHTTP(t *testing.T) {
	t.Parallel()
	client, err := NewAllowlistClient(time.Second, "chatgpt.com")
	if err != nil {
		t.Fatal(err)
	}

	for _, target := range []string{
		"https://telemetry.example.com/api/usage",
		"http://chatgpt.com/backend-api/wham/usage",
	} {
		request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.Do(request)
		if err == nil {
			t.Fatalf("request to %s unexpectedly allowed", target)
		}
	}
}

func TestCanonicalHost(t *testing.T) {
	t.Parallel()
	if got := canonicalHost("CHATGPT.com:443"); got != "chatgpt.com" {
		t.Fatalf("canonicalHost = %q", got)
	}
	if got := canonicalHost("example.com."); !strings.EqualFold(got, "example.com") {
		t.Fatalf("canonicalHost trailing dot = %q", got)
	}
}
