package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestReplaceReplacesExistingFile(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "state.tmp")
	destination := filepath.Join(directory, "state.json")
	if err := os.WriteFile(source, []byte("new state"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("old state"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Replace(source, destination); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(raw), "new state"; got != want {
		t.Fatalf("destination content = %q, want %q", got, want)
	}
	if _, err := os.Stat(source); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still exists after replacement: %v", err)
	}
}

func TestReplaceErrorIdentifiesSourceAndDestination(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "missing.tmp")
	destination := filepath.Join(directory, "state.json")

	err := Replace(source, destination)
	if err == nil {
		t.Fatal("Replace unexpectedly succeeded for a missing source")
	}
	for _, path := range []string{source, destination} {
		if !strings.Contains(err.Error(), strconv.Quote(path)) {
			t.Fatalf("error %q does not identify path %q", err, path)
		}
	}
}
