package atomicfile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type sample struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func readSample(t *testing.T, path string) sample {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got sample
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return got
}

func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tmp") {
			t.Fatalf("temporary file left behind: %s", entry.Name())
		}
	}
}

func TestWriteJSONCreatesParentsAndWritesValue(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "nested", "state.json")

	if err := WriteJSON(path, sample{Name: "a<b>", Count: 3}); err != nil {
		t.Fatal(err)
	}

	if got := readSample(t, path); got != (sample{Name: "a<b>", Count: 3}) {
		t.Fatalf("decoded = %+v", got)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "a<b>") {
		t.Fatalf("HTML should not be escaped by default: %s", raw)
	}
	info, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o700 {
		t.Fatalf("directory mode = %o, want 700", mode)
	}
	assertNoTempFiles(t, filepath.Dir(path))
}

func TestWriteJSONUsesPrivateFileMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := WriteJSON(path, sample{Name: "x"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("file mode = %o, want 600", mode)
	}
}

func TestWriteJSONReplacesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := WriteJSON(path, sample{Name: "old", Count: 1}); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSON(path, sample{Name: "new", Count: 2}); err != nil {
		t.Fatal(err)
	}
	if got := readSample(t, path); got != (sample{Name: "new", Count: 2}) {
		t.Fatalf("decoded = %+v", got)
	}
}

func TestWriteJSONEncodeFailureKeepsOldFileAndCleansTemp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := WriteJSON(path, sample{Name: "keep", Count: 7}); err != nil {
		t.Fatal(err)
	}

	err := WriteJSON(path, map[string]any{"bad": make(chan int)}, WithTempPattern(".state-*.tmp"))
	if err == nil {
		t.Fatal("WriteJSON unexpectedly succeeded for an unencodable value")
	}

	if got := readSample(t, path); got != (sample{Name: "keep", Count: 7}) {
		t.Fatalf("old content was modified: %+v", got)
	}
	assertNoTempFiles(t, dir)
}

func TestWriteJSONWithSyncDirAndCustomOptions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	err := WriteJSON(
		path,
		sample{Name: "<tag>"},
		WithSyncDir(true),
		WithEscapeHTML(true),
		WithTempPattern(".custom-*.tmp"),
		WithFileMode(0o640),
	)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "<tag>") {
		t.Fatalf("HTML should be escaped with WithEscapeHTML(true): %s", raw)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o640 {
		t.Fatalf("file mode = %o, want 640", mode)
	}
	assertNoTempFiles(t, dir)
}

func TestSyncDirMissingDirectory(t *testing.T) {
	if err := SyncDir(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("SyncDir unexpectedly succeeded for a missing directory")
	}
}
