//go:build !nosqlite

package providers

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"runtime"

	_ "github.com/mattn/go-sqlite3"
)

func windsurfStateDBPath(home string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Windsurf", "User", "globalStorage", "state.vscdb")
	case "linux":
		return filepath.Join(home, ".config", "Windsurf", "User", "globalStorage", "state.vscdb")
	default:
		return ""
	}
}

func readWindsurfDesktopAPIKey(home string) string {
	dbPath := windsurfStateDBPath(home)
	if dbPath == "" {
		return ""
	}
	info, err := os.Stat(dbPath)
	if err != nil || info.IsDir() {
		return ""
	}
	uri := (&url.URL{
		Scheme:   "file",
		Path:     dbPath,
		RawQuery: "mode=ro&immutable=1",
	}).String()
	db, err := sql.Open("sqlite3", uri)
	if err != nil {
		return ""
	}
	defer func() { _ = db.Close() }()

	var raw string
	if err := db.QueryRow("SELECT value FROM ItemTable WHERE key = 'windsurfAuthStatus'").Scan(&raw); err != nil {
		return ""
	}
	return parseWindsurfAuthStatusAPIKey(raw)
}
