package providers

import (
	"os"
	"path/filepath"
	"testing"
)

// Cursor credentials must come from Decade's own data directory and nowhere
// else. Other usage trackers cache the same file under XDG paths, and silently
// picking one of those up would make Decade read another tool's account.
func TestResolveCursorTokenIgnoresCredentialsOutsideDecade(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	payload := []byte(`{"activeAccountId":"account","accounts":{"account":{"sessionToken":"shared-token"}}}`)

	foreignPath := filepath.Join(home, ".local", "share", "another-tracker", "cursor-credentials.json")
	if err := os.MkdirAll(filepath.Dir(foreignPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(foreignPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if token, _ := resolveCursorToken(""); token != "" {
		t.Fatalf("resolved Cursor token from foreign runtime data: %q", token)
	}

	decadePath := filepath.Join(home, "Decade", "cursor-credentials.json")
	if err := os.MkdirAll(filepath.Dir(decadePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(decadePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if token, _ := resolveCursorToken(decadePath); token != "shared-token" {
		t.Fatalf("resolved Decade Cursor token = %q", token)
	}
}
