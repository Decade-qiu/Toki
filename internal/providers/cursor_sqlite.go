//go:build !nosqlite

package providers

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	_ "github.com/mattn/go-sqlite3"
)

func cursorDesktopStateDBPath(home string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Cursor", "User", "globalStorage", "state.vscdb")
	case "linux":
		return filepath.Join(home, ".config", "Cursor", "User", "globalStorage", "state.vscdb")
	default:
		return ""
	}
}

func readCursorDesktopToken(home string) string {
	dbPath := cursorDesktopStateDBPath(home)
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

	var token string
	if err := db.QueryRow("SELECT value FROM ItemTable WHERE key = 'cursorAuth/accessToken'").Scan(&token); err != nil {
		return ""
	}
	return strings.TrimSpace(token)
}
