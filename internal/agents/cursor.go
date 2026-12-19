package agents

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const defaultCursorFetchTimeout = 8 * time.Second
const maxCursorFetchTimeout = 120 * time.Second
const defaultCursorCacheTTL = time.Hour
const defaultCursorCacheMaxAge = 24 * time.Hour
const defaultCursorRefreshInterval = 30 * time.Minute
const cursorBrowserUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36"

var errCursorFetchTimeout = errors.New("cursor fetch timeout")

// cursorGenericUA is an honest, non-Chrome User-Agent. cursor.com's bot
// mitigation rejects the spoofed Chrome UA (cursorBrowserUA) with 403 when the
// TLS fingerprint is Go/curl rather than a real browser — a 403 the CLI used to
// misreport as an expired session. A generic UA avoids that UA/fingerprint
// mismatch, so it is tried first; cursorBrowserUA stays as a fallback so users
// currently served only by the Chrome UA do not regress.
const cursorGenericUA = "Mozilla/5.0"

// cursorUserAgents are the User-Agent values to try per request, best-first.
var cursorUserAgents = []string{cursorGenericUA, cursorBrowserUA}

type CursorReader struct {
	stateDBPath string
}

func NewCursorReader(stateDBPath string) *CursorReader {
	return &CursorReader{stateDBPath: stateDBPath}
}

func (r *CursorReader) ReadAccessToken() (string, error) {
	db, err := sql.Open(sqliteDriver, r.stateDBPath+"?mode=ro")
	if err != nil {
		return "", fmt.Errorf("open state db: %w", err)
	}
	defer db.Close()

	var token string
	err = db.QueryRow("SELECT value FROM ItemTable WHERE key = 'cursorAuth/accessToken'").Scan(&token)
	if err != nil {
		return "", fmt.Errorf("read access token: %w", err)
	}
	return strings.TrimSpace(token), nil
}

// WorkspaceInfo from Cursor's workspace storage
type WorkspaceInfo struct {
	Path string
	Hash string
}

func (r *CursorReader) ListWorkspaces() ([]WorkspaceInfo, error) {
	home, _ := os.UserHomeDir()
	baseDir, ok := cursorWorkspaceStorageDir(home)
	if !ok {
		return nil, nil
	}

	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return nil, fmt.Errorf("read cursor workspace storage %s: %w", baseDir, err)
	}

	var workspaces []WorkspaceInfo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		wsPath := filepath.Join(baseDir, e.Name(), "workspace.json")
		data, err := os.ReadFile(wsPath)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("read cursor workspace metadata %s: %w", wsPath, err)
		}
		var ws struct {
			Folder string `json:"folder"`
		}
		if err := json.Unmarshal(data, &ws); err != nil {
			return nil, fmt.Errorf("parse cursor workspace metadata %s: %w", wsPath, err)
		}
		if ws.Folder == "" {
			continue
		}
		folder := ws.Folder
		folder = strings.TrimPrefix(folder, "file://")
		workspaces = append(workspaces, WorkspaceInfo{
			Path: folder,
			Hash: e.Name(),
		})
	}
	return workspaces, nil
}

func cursorCacheDir() string {
	if statePaths.cursorCache != "" {
		return filepath.Dir(statePaths.cursorCache)
	}
	return statePath("cursor-cache")
}

func cursorCachePath() string {
	if statePaths.cursorCache != "" {
		return statePaths.cursorCache
	}
	return filepath.Join(cursorCacheDir(), "usage.csv")
}

type cursorCacheInfo struct {
	CSV     string
	Path    string
	ModTime time.Time
	Age     time.Duration
}

type cursorCacheMeta struct {
	Version          int    `json:"version"`
	LastFetchAttempt string `json:"lastFetchAttempt,omitempty"`
	LastFetchSuccess string `json:"lastFetchSuccess,omitempty"`
	LastFetchError   string `json:"lastFetchError,omitempty"`
}

func writeCursorCache(csv string) error {
	dir := cursorCacheDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := cursorCachePath()
	tmp, err := os.CreateTemp(dir, ".usage-*.csv")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.WriteString(csv); err != nil {
		tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Chmod(tmpPath, 0600); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return writeCursorCacheMeta(cursorCacheMeta{
		Version:          1,
		LastFetchAttempt: now,
		LastFetchSuccess: now,
	})
}

func readCursorCacheInfo() (*cursorCacheInfo, bool) {
	path := cursorCachePath()
	info, err := os.Stat(path)
	if err != nil {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	age := time.Since(info.ModTime())
	if age < 0 {
		age = 0
	}
	return &cursorCacheInfo{
		CSV:     string(data),
		Path:    path,
		ModTime: info.ModTime(),
		Age:     age,
	}, true
}

func readCursorCacheFileInfo() (*cursorCacheInfo, bool) {
	path := cursorCachePath()
	info, err := os.Stat(path)
	if err != nil {
		return nil, false
	}
	age := time.Since(info.ModTime())
	if age < 0 {
		age = 0
	}
	return &cursorCacheInfo{
		Path:    path,
		ModTime: info.ModTime(),
		Age:     age,
	}, true
}

func cursorCacheMetaPath() string {
	if path := strings.TrimSpace(os.Getenv("DECADE_COLLECTOR_CURSOR_CACHE_META_PATH")); path != "" {
		return path
	}
	if strings.TrimSpace(os.Getenv("DECADE_COLLECTOR_CURSOR_CACHE_PATH")) != "" {
		return cursorCachePath() + ".meta.json"
	}
	return filepath.Join(cursorCacheDir(), "usage.meta.json")
}

func readCursorCacheMeta() cursorCacheMeta {
	data, err := os.ReadFile(cursorCacheMetaPath())
	if err != nil {
		return cursorCacheMeta{}
	}
	var meta cursorCacheMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return cursorCacheMeta{}
	}
	return meta
}

func writeCursorCacheMeta(meta cursorCacheMeta) error {
	dir := filepath.Dir(cursorCacheMetaPath())
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if meta.Version == 0 {
		meta.Version = 1
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(cursorCacheMetaPath(), data, 0600)
}

func recordCursorFetchFailure(err error) {
	meta := readCursorCacheMeta()
	meta.Version = 1
	meta.LastFetchAttempt = time.Now().UTC().Format(time.RFC3339Nano)
	if err != nil {
		meta.LastFetchError = err.Error()
	}
	_ = writeCursorCacheMeta(meta)
}

func cursorCacheTTL() time.Duration {
	return cursorDurationEnv("DECADE_COLLECTOR_CURSOR_CACHE_TTL", defaultCursorCacheTTL, 0, 24*time.Hour)
}

func cursorCacheMaxAge() time.Duration {
	return cursorDurationEnv("DECADE_COLLECTOR_CURSOR_CACHE_MAX_AGE", defaultCursorCacheMaxAge, cursorCacheTTL(), 7*24*time.Hour)
}

func cursorRefreshInterval() time.Duration {
	return cursorDurationEnv("DECADE_COLLECTOR_CURSOR_REFRESH_INTERVAL", defaultCursorRefreshInterval, 0, 24*time.Hour)
}

func cursorFetchTimeout() time.Duration {
	return cursorDurationEnv("DECADE_COLLECTOR_CURSOR_FETCH_TIMEOUT", defaultCursorFetchTimeout, 10*time.Millisecond, maxCursorFetchTimeout)
}

func cursorDurationEnv(name string, fallback, minValue, maxValue time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	var d time.Duration
	if parsed, err := time.ParseDuration(raw); err == nil {
		d = parsed
	} else if seconds, err := strconv.ParseFloat(raw, 64); err == nil {
		d = time.Duration(seconds * float64(time.Second))
	} else {
		return fallback
	}
	if d < minValue {
		return minValue
	}
	if maxValue > 0 && d > maxValue {
		return maxValue
	}
	return d
}

func cursorCacheRefreshDue() bool {
	meta := readCursorCacheMeta()
	if meta.LastFetchSuccess == "" {
		return true
	}
	lastSuccess, err := time.Parse(time.RFC3339Nano, meta.LastFetchSuccess)
	if err != nil {
		return true
	}
	return time.Since(lastSuccess) >= cursorRefreshInterval()
}

func cursorCSVURL() string {
	baseURL := os.Getenv("CURSOR_WEB_BASE_URL")
	if baseURL == "" {
		baseURL = "https://cursor.com"
	}
	return strings.TrimRight(baseURL, "/") + "/api/dashboard/export-usage-events-csv?strategy=tokens"
}

func isCursorUsageCSV(text string) bool {
	return strings.HasPrefix(text, "Date,") || strings.HasPrefix(text, "Date\t")
}

// cursorFetchWithFallback issues GET <url> with the given Accept header,
// trying three transports in order (Go net/http → system curl → python3) and
// each token-derived cookie candidate. The first response that satisfies
// validate wins. Every transport tries a generic User-Agent before the spoofed
// Chrome UA (see cursorUserAgents) so it bypasses the bot mitigation that
// otherwise rejects the Chrome UA with 403.
func cursorFetchWithFallback(url, accept, token string, validate func(string) bool) (string, error) {
	// Guard the destination before ANY transport runs, not just curl: the session
	// cookie (WorkosCursorSessionToken) is attached on all three transports
	// (Go-http, curl, python), so a CURSOR_WEB_BASE_URL pointing at an attacker
	// host must be rejected up front or the Go-http / python paths would leak the
	// token in cleartext. cursorURLAllowed permits cursor.com (+ subdomains) over
	// https and loopback over http only.
	if !cursorURLAllowed(strings.TrimSpace(url)) {
		return "", fmt.Errorf("refusing to send cursor session cookie to disallowed URL")
	}
	cookieValues := cursorSessionCookieValues(token)
	jwt := extractCursorJWT(token)
	if jwt == "" {
		jwt = token
	}
	timeout := cursorFetchTimeout()
	deadline := time.Now().Add(timeout)

	started := time.Now()
	if text, err := cursorFetchHTTPWithDeadline(url, accept, cookieValues, jwt, validate, deadline); err == nil {
		logTiming("parse.cursor-fetch.http", started, "ok=1")
		return text, nil
	} else {
		logTiming("parse.cursor-fetch.http", started, "err=1")
		if errors.Is(err, errCursorFetchTimeout) {
			return "", fmt.Errorf("%w after %s", errCursorFetchTimeout, formatTimingDuration(timeout))
		}
		if errors.Is(err, context.Canceled) {
			return "", err
		}
	}
	started = time.Now()
	if text, err := cursorFetchCurlWithDeadline(url, accept, cookieValues, validate, deadline); err == nil {
		logTiming("parse.cursor-fetch.curl", started, "ok=1")
		return text, nil
	} else {
		logTiming("parse.cursor-fetch.curl", started, "err=1")
		if errors.Is(err, errCursorFetchTimeout) {
			return "", fmt.Errorf("%w after %s", errCursorFetchTimeout, formatTimingDuration(timeout))
		}
		if errors.Is(err, context.Canceled) {
			return "", err
		}
	}
	started = time.Now()
	if text, err := cursorFetchPythonWithDeadline(url, accept, cookieValues, validate, deadline); err == nil {
		logTiming("parse.cursor-fetch.python", started, "ok=1")
		return text, nil
	} else {
		logTiming("parse.cursor-fetch.python", started, "err=1")
		if errors.Is(err, errCursorFetchTimeout) {
			return "", fmt.Errorf("%w after %s", errCursorFetchTimeout, formatTimingDuration(timeout))
		}
		if errors.Is(err, context.Canceled) {
			return "", err
		}
	}
	return "", fmt.Errorf("all transports failed")
}

// fetchCursorUsageCSV fetches the usage CSV from cursor.com dashboard.
func fetchCursorUsageCSV(token string) (string, error) {
	text, err := cursorFetchWithFallback(cursorCSVURL(), "text/csv,*/*;q=0.8", token, isCursorUsageCSV)
	if err != nil {
		return "", fmt.Errorf("cursor CSV export auth failed: %w", err)
	}
	return text, nil
}

func fetchCursorUsageCSVToCacheFile(token string) (*cursorCacheInfo, error) {
	return fetchCursorUsageCSVToCacheFileContext(context.Background(), token)
}

func fetchCursorUsageCSVToCacheFileContext(ctx context.Context, token string) (*cursorCacheInfo, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	if !cursorURLAllowed(cursorCSVURL()) {
		return nil, fmt.Errorf("refusing to send cursor session cookie to disallowed URL")
	}
	dir := cursorCacheDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	cookieValues := cursorSessionCookieValues(token)
	jwt := extractCursorJWT(token)
	if jwt == "" {
		jwt = token
	}
	timeout := cursorFetchTimeout()
	deadline := time.Now().Add(timeout)
	url := cursorCSVURL()
	accept := "text/csv,*/*;q=0.8"

	started := time.Now()
	if err := cursorFetchHTTPToCacheFile(ctx, url, accept, cookieValues, jwt, deadline); err == nil {
		logTiming("parse.cursor-fetch.http", started, "ok=1")
		return cursorCacheFileInfoOrError()
	} else {
		logTiming("parse.cursor-fetch.http", started, "err=1")
		if errors.Is(err, errCursorFetchTimeout) {
			return nil, fmt.Errorf("%w after %s", errCursorFetchTimeout, formatTimingDuration(timeout))
		}
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
	}
	started = time.Now()
	if err := cursorFetchCurlToCacheFile(ctx, url, accept, cookieValues, deadline); err == nil {
		logTiming("parse.cursor-fetch.curl", started, "ok=1")
		return cursorCacheFileInfoOrError()
	} else {
		logTiming("parse.cursor-fetch.curl", started, "err=1")
		if errors.Is(err, errCursorFetchTimeout) {
			return nil, fmt.Errorf("%w after %s", errCursorFetchTimeout, formatTimingDuration(timeout))
		}
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
	}
	started = time.Now()
	if err := cursorFetchPythonToCacheFile(ctx, url, accept, cookieValues, deadline); err == nil {
		logTiming("parse.cursor-fetch.python", started, "ok=1")
		return cursorCacheFileInfoOrError()
	} else {
		logTiming("parse.cursor-fetch.python", started, "err=1")
		if errors.Is(err, errCursorFetchTimeout) {
			return nil, fmt.Errorf("%w after %s", errCursorFetchTimeout, formatTimingDuration(timeout))
		}
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("all transports failed")
}

func cursorCacheFileInfoOrError() (*cursorCacheInfo, error) {
	info, ok := readCursorCacheFileInfo()
	if !ok {
		return nil, fmt.Errorf("cursor CSV cache file missing after fetch")
	}
	return info, nil
}

func cursorFetchHTTPToCacheFile(parent context.Context, url, accept string, cookieValues []string, jwt string, deadline time.Time) error {
	sessionCookie := "WorkosCursorSessionToken"
	type attempt struct {
		headers map[string]string
	}
	var attempts []attempt
	for _, cv := range cookieValues {
		attempts = append(attempts,
			attempt{headers: map[string]string{
				"Cookie":  sessionCookie + "=" + cv,
				"Referer": "https://www.cursor.com/settings",
			}},
			attempt{headers: map[string]string{
				"Authorization": "Bearer " + jwt,
				"Cookie":        sessionCookie + "=" + cv,
				"Referer":       "https://www.cursor.com/settings",
			}},
		)
	}
	attempts = append(attempts, attempt{headers: map[string]string{"Authorization": "Bearer " + jwt}})
	for _, a := range attempts {
		for _, ua := range cursorUserAgents {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				return errCursorFetchTimeout
			}
			err := cursorWriteCacheFile(func(w io.Writer) error {
				ctx, cancel, remaining, err := cursorFetchAttemptContext(parent, deadline)
				if err != nil {
					return err
				}
				defer cancel()
				client := &http.Client{Timeout: remaining}
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
				if err != nil {
					return err
				}
				req.Header.Set("Accept", accept)
				req.Header.Set("User-Agent", ua)
				for k, v := range a.headers {
					req.Header.Set(k, v)
				}
				resp, err := client.Do(req)
				if err != nil {
					if err := cursorFetchContextError(ctx.Err()); err != nil {
						return err
					}
					if time.Until(deadline) <= 0 {
						return errCursorFetchTimeout
					}
					return err
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					_, _ = io.Copy(io.Discard, resp.Body)
					return fmt.Errorf("cursor http status %d", resp.StatusCode)
				}
				_, err = io.Copy(w, resp.Body)
				return err
			})
			if err == nil {
				return nil
			}
			if errors.Is(err, errCursorFetchTimeout) {
				return err
			}
		}
	}
	return fmt.Errorf("cursor http failed")
}

func cursorFetchCurlToCacheFile(parent context.Context, url, accept string, cookieValues []string, deadline time.Time) error {
	if _, err := exec.LookPath("curl"); err != nil {
		return err
	}
	if !cursorURLAllowed(url) {
		return fmt.Errorf("invalid cursor URL scheme")
	}
	sessionCookie := "WorkosCursorSessionToken"
	for _, cv := range cookieValues {
		cv = strings.ReplaceAll(strings.ReplaceAll(cv, "\n", ""), "\r", "")
		for _, ua := range cursorUserAgents {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				return errCursorFetchTimeout
			}
			err := cursorWriteCacheFile(func(w io.Writer) error {
				ctx, cancel, _, err := cursorFetchAttemptContext(parent, deadline)
				if err != nil {
					return err
				}
				defer cancel()
				cmd := exec.CommandContext(ctx, "curl", "-fsS", "--max-time", cursorTimeoutArg(remaining), url,
					"-H", "Cookie: "+sessionCookie+"="+cv,
					"-H", "Accept: "+accept,
					"-H", "User-Agent: "+ua,
				)
				cmd.Stdout = w
				err = cmd.Run()
				if cursorCommandTimedOut(ctx.Err(), err) {
					return errCursorFetchTimeout
				}
				if err := cursorFetchContextError(ctx.Err()); err != nil {
					return err
				}
				return err
			})
			if err == nil {
				return nil
			}
			if errors.Is(err, errCursorFetchTimeout) {
				return err
			}
		}
	}
	return fmt.Errorf("cursor curl failed")
}

func cursorFetchPythonToCacheFile(parent context.Context, url, accept string, cookieValues []string, deadline time.Time) error {
	if _, err := exec.LookPath("python3"); err != nil {
		return err
	}
	for _, cv := range cookieValues {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return errCursorFetchTimeout
		}
		err := cursorWriteCacheFile(func(w io.Writer) error {
			ctx, cancel, _, err := cursorFetchAttemptContext(parent, deadline)
			if err != nil {
				return err
			}
			defer cancel()
			cmd := exec.CommandContext(ctx, "python3", "-c", cursorFetchPythonScript)
			cmd.Env = append(os.Environ(),
				"CURSOR_COOKIE="+cv,
				"CURSOR_URL="+url,
				"CURSOR_ACCEPT="+accept,
				"CURSOR_TIMEOUT_SECONDS="+cursorTimeoutArg(remaining),
			)
			cmd.Stdout = w
			err = cmd.Run()
			if cursorCommandTimedOut(ctx.Err(), err) {
				return errCursorFetchTimeout
			}
			if err := cursorFetchContextError(ctx.Err()); err != nil {
				return err
			}
			return err
		})
		if err == nil {
			return nil
		}
		if errors.Is(err, errCursorFetchTimeout) {
			return err
		}
	}
	return fmt.Errorf("cursor python failed")
}

func cursorWriteCacheFile(write func(io.Writer) error) error {
	path := cursorCachePath()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".usage-*.csv")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	err = write(tmp)
	closeErr := tmp.Close()
	if err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return closeErr
	}
	if !cursorCSVFileLooksValid(tmpPath) {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("cursor CSV export returned invalid response")
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return writeCursorCacheMeta(cursorCacheMeta{
		Version:          1,
		LastFetchAttempt: now,
		LastFetchSuccess: now,
	})
}

func cursorCSVFileLooksValid(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 256)
	n, err := f.Read(buf)
	if err != nil && err != io.EOF {
		return false
	}
	return isCursorUsageCSV(string(buf[:n]))
}

func cursorFetchHTTPWithDeadline(url, accept string, cookieValues []string, jwt string, validate func(string) bool, deadline time.Time) (string, error) {
	sessionCookie := "WorkosCursorSessionToken"

	type attempt struct {
		headers map[string]string
	}

	var attempts []attempt
	for _, cv := range cookieValues {
		attempts = append(attempts,
			attempt{headers: map[string]string{
				"Cookie":  sessionCookie + "=" + cv,
				"Referer": "https://www.cursor.com/settings",
			}},
			attempt{headers: map[string]string{
				"Authorization": "Bearer " + jwt,
				"Cookie":        sessionCookie + "=" + cv,
				"Referer":       "https://www.cursor.com/settings",
			}},
		)
	}
	attempts = append(attempts,
		attempt{headers: map[string]string{"Authorization": "Bearer " + jwt}},
	)

	for _, a := range attempts {
		for _, ua := range cursorUserAgents {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				return "", errCursorFetchTimeout
			}
			ctx, cancel, remaining, err := cursorFetchAttemptContext(context.Background(), deadline)
			if err != nil {
				return "", err
			}
			client := &http.Client{Timeout: remaining}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				cancel()
				return "", err
			}
			req.Header.Set("Accept", accept)
			req.Header.Set("User-Agent", ua)
			for k, v := range a.headers {
				req.Header.Set(k, v)
			}

			resp, err := client.Do(req)
			if err != nil {
				cancel()
				if err := cursorFetchContextError(ctx.Err()); err != nil {
					return "", err
				}
				if time.Until(deadline) <= 0 {
					return "", errCursorFetchTimeout
				}
				return "", err
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			cancel()
			if err != nil {
				return "", err
			}
			text := string(body)
			if resp.StatusCode == 200 && validate(text) {
				return text, nil
			}
		}
	}
	return "", fmt.Errorf("cursor http failed")
}

// cursorURLAllowed permits https to any host, and http ONLY to a loopback
// address (local/test). The Cursor session cookie (WorkosCursorSessionToken)
// must never travel in cleartext to a remote host, so plaintext is restricted to
// loopback. Prefix checks alone are unsafe (e.g. "http://localhost.evil.com"
// satisfies a "http://localhost" prefix), so parse and verify the host.
func cursorURLAllowed(raw string) bool {
	u, err := neturl.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	host := u.Hostname()
	switch u.Scheme {
	case "https":
		// Only cursor.com and its subdomains over https. Any other https host
		// (e.g. a malicious CURSOR_WEB_BASE_URL) must NOT receive the session
		// cookie; loopback dev/testing goes through the http branch below.
		return host == "cursor.com" || strings.HasSuffix(host, ".cursor.com")
	case "http":
		if host == "localhost" {
			return true
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return true
		}
	}
	return false
}

func cursorFetchCurlWithDeadline(url, accept string, cookieValues []string, validate func(string) bool, deadline time.Time) (string, error) {
	if _, err := exec.LookPath("curl"); err != nil {
		return "", err
	}

	url = strings.TrimSpace(url)
	if !cursorURLAllowed(url) {
		return "", fmt.Errorf("invalid cursor URL scheme")
	}

	sessionCookie := "WorkosCursorSessionToken"
	for _, cv := range cookieValues {
		cv = strings.ReplaceAll(strings.ReplaceAll(cv, "\n", ""), "\r", "")
		for _, ua := range cursorUserAgents {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				return "", errCursorFetchTimeout
			}
			ctx, cancel, _, err := cursorFetchAttemptContext(context.Background(), deadline)
			if err != nil {
				return "", err
			}
			cmd := exec.CommandContext(ctx, "curl", "-fsS", "--max-time", cursorTimeoutArg(remaining), url,
				"-H", "Cookie: "+sessionCookie+"="+cv,
				"-H", "Accept: "+accept,
				"-H", "User-Agent: "+ua,
			)
			out, err := cmd.Output()
			timedOut := cursorCommandTimedOut(ctx.Err(), err)
			ctxErr := ctx.Err()
			cancel()
			if timedOut {
				return "", errCursorFetchTimeout
			}
			if err := cursorFetchContextError(ctxErr); err != nil {
				return "", err
			}
			if err != nil {
				continue
			}
			text := string(out)
			if validate(text) {
				return text, nil
			}
		}
	}
	return "", fmt.Errorf("cursor curl failed")
}

const cursorFetchPythonScript = `
import os
import sys
import urllib.request

cookie = os.environ.get("CURSOR_COOKIE", "")
url = os.environ.get("CURSOR_URL", "")
accept = os.environ.get("CURSOR_ACCEPT", "*/*")
timeout = float(os.environ.get("CURSOR_TIMEOUT_SECONDS", "8"))
if not cookie or not url:
    sys.exit(2)
req = urllib.request.Request(url)
req.add_header("Cookie", "WorkosCursorSessionToken=" + cookie)
req.add_header("Referer", "https://www.cursor.com/settings")
req.add_header("Accept", accept)
req.add_header("User-Agent", "Mozilla/5.0")
with urllib.request.urlopen(req, timeout=timeout) as resp:
    sys.stdout.write(resp.read().decode("utf-8"))
	`

func cursorFetchPythonWithDeadline(url, accept string, cookieValues []string, validate func(string) bool, deadline time.Time) (string, error) {
	if _, err := exec.LookPath("python3"); err != nil {
		return "", err
	}

	for _, cv := range cookieValues {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return "", errCursorFetchTimeout
		}
		ctx, cancel, _, err := cursorFetchAttemptContext(context.Background(), deadline)
		if err != nil {
			return "", err
		}
		cmd := exec.CommandContext(ctx, "python3", "-c", cursorFetchPythonScript)
		cmd.Env = append(os.Environ(),
			"CURSOR_COOKIE="+cv,
			"CURSOR_URL="+url,
			"CURSOR_ACCEPT="+accept,
			"CURSOR_TIMEOUT_SECONDS="+cursorTimeoutArg(remaining),
		)
		out, err := cmd.Output()
		timedOut := cursorCommandTimedOut(ctx.Err(), err)
		ctxErr := ctx.Err()
		cancel()
		if timedOut {
			return "", errCursorFetchTimeout
		}
		if err := cursorFetchContextError(ctxErr); err != nil {
			return "", err
		}
		if err != nil {
			continue
		}
		text := string(out)
		if validate(text) {
			return text, nil
		}
	}
	return "", fmt.Errorf("cursor python failed")
}

func cursorFetchAttemptContext(parent context.Context, deadline time.Time) (context.Context, context.CancelFunc, time.Duration, error) {
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return nil, nil, 0, errCursorFetchTimeout
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, remaining)
	if err := ctx.Err(); err != nil {
		cancel()
		return nil, nil, 0, err
	}
	return ctx, cancel, remaining, nil
}

func cursorFetchContextError(ctxErr error) error {
	if errors.Is(ctxErr, context.DeadlineExceeded) {
		return errCursorFetchTimeout
	}
	if errors.Is(ctxErr, context.Canceled) {
		return ctxErr
	}
	return nil
}

func cursorCommandTimedOut(ctxErr error, cmdErr error) bool {
	return cmdErr != nil && errors.Is(ctxErr, context.DeadlineExceeded)
}

func cursorTimeoutArg(timeout time.Duration) string {
	if timeout < time.Millisecond {
		timeout = time.Millisecond
	}
	return strconv.FormatFloat(timeout.Seconds(), 'f', 3, 64)
}

func decodeJwtSub(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return ""
	}
	payload := parts[1]
	payload = strings.ReplaceAll(payload, "-", "+")
	payload = strings.ReplaceAll(payload, "_", "/")
	for len(payload)%4 != 0 {
		payload += "="
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return ""
	}
	var claims struct {
		Sub string `json:"sub"`
	}
	if json.Unmarshal(data, &claims) != nil {
		return ""
	}
	sub := strings.TrimSpace(claims.Sub)
	// WorkosCursorSessionToken uses the bare user_… id; Auth0 JWTs embed
	// "auth0|user_…". Strip the provider prefix so cookie construction matches
	// the browser session format.
	if idx := strings.LastIndex(sub, "|"); idx >= 0 && idx+1 < len(sub) {
		sub = sub[idx+1:]
	}
	return sub
}

// parseCursorCSV parses cursor's usage CSV into TokenEntry records.
// Supports three schema versions:
//   - v1: Date, Model, Input (w/ Cache Write), Input (w/o Cache Write), Cache Read, Output Tokens, Cost, Cost to you
//   - v2: Date, Kind, Model, Max Mode, ... (adds Kind column for chat/agent/autocomplete)
//   - v3: Date, Cloud Agent ID, Automation ID, Kind, Model, ... (adds agent tracking columns)
func parseCursorCSV(csv string) []TokenEntry {
	rows := parseCSVRows(csv)
	if len(rows) < 2 {
		return nil
	}

	header := rows[0]
	indexes := cursorCSVIndexes(header)
	if indexes.dateIdx < 0 || indexes.modelIdx < 0 {
		return nil
	}

	var entries []TokenEntry
	for _, row := range rows[1:] {
		if entry, ok := cursorEntryFromCSVRow(row, indexes); ok {
			entries = append(entries, entry)
		}
	}
	return entries
}

func parseCursorCSVReader(r io.Reader, visit func(TokenEntry) error) (int, bool, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	reader.ReuseRecord = true
	header, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if len(header) == 0 || strings.TrimSpace(header[0]) != "Date" {
		return 0, false, nil
	}
	indexes := cursorCSVIndexes(header)
	if indexes.dateIdx < 0 || indexes.modelIdx < 0 {
		return 0, false, nil
	}
	count := 0
	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return count, true, nil
		}
		if err != nil {
			return count, true, err
		}
		entry, ok := cursorEntryFromCSVRow(row, indexes)
		if !ok {
			continue
		}
		if err := visit(entry); err != nil {
			return count, true, err
		}
		count++
	}
}

type cursorCSVColumnIndexes struct {
	dateIdx            int
	modelIdx           int
	kindIdx            int
	inputCacheWriteIdx int
	inputNoCacheIdx    int
	cacheReadIdx       int
	outputIdx          int
	costIdx            int
}

func cursorCSVIndexes(header []string) cursorCSVColumnIndexes {
	idx := func(name string) int {
		for i, h := range header {
			if strings.TrimSpace(h) == name {
				return i
			}
		}
		return -1
	}
	return cursorCSVColumnIndexes{
		dateIdx:            idx("Date"),
		modelIdx:           idx("Model"),
		kindIdx:            idx("Kind"),
		inputCacheWriteIdx: idx("Input (w/ Cache Write)"),
		inputNoCacheIdx:    idx("Input (w/o Cache Write)"),
		cacheReadIdx:       idx("Cache Read"),
		outputIdx:          idx("Output Tokens"),
		costIdx:            idx("Cost"),
	}
}

func cursorEntryFromCSVRow(row []string, indexes cursorCSVColumnIndexes) (TokenEntry, bool) {
	if len(row) == 1 && strings.TrimSpace(row[0]) == "" {
		return TokenEntry{}, false
	}
	ts := parseCSVDate(safeIdx(row, indexes.dateIdx))
	model := strings.TrimSpace(safeIdx(row, indexes.modelIdx))
	if ts.IsZero() || model == "" {
		return TokenEntry{}, false
	}

	kindHint := ""
	if indexes.kindIdx >= 0 {
		kindHint = strings.ToLower(strings.TrimSpace(safeIdx(row, indexes.kindIdx)))
		// Skip failed/aborted rows that Cursor explicitly marks as uncharged.
		if strings.Contains(kindHint, "not charged") ||
			strings.HasPrefix(kindHint, "errored") ||
			strings.HasPrefix(kindHint, "aborted") {
			return TokenEntry{}, false
		}
	}

	inputCacheWrite := csvInt(safeIdx(row, indexes.inputCacheWriteIdx))
	inputNoCache := csvInt(safeIdx(row, indexes.inputNoCacheIdx))
	cacheRead := csvInt(safeIdx(row, indexes.cacheReadIdx))
	output := csvInt(safeIdx(row, indexes.outputIdx))
	if inputCacheWrite+inputNoCache+cacheRead+output == 0 {
		return TokenEntry{}, false
	}

	source := "cursor"
	if kindHint != "" {
		switch kindHint {
		case "agent", "cloud agent":
			source = "cursor-agent"
		case "autocomplete", "tab":
			source = "cursor-autocomplete"
		}
	}

	var costCents int64
	if indexes.costIdx >= 0 {
		costCents = parseCursorCost(safeIdx(row, indexes.costIdx))
	}
	_ = costCents // cost is tracked server-side via pricing service

	return TokenEntry{
		Source:                   source,
		Model:                    model,
		Project:                  "unknown",
		Timestamp:                ts,
		InputTokens:              inputNoCache,
		OutputTokens:             output,
		CachedInputTokens:        cacheRead,
		CacheCreationInputTokens: inputCacheWrite,
		// CSV export rows are daily aggregates keyed by date+model+kind.
		// Re-exporting the same CSV or re-running ParseCursor will
		// otherwise duplicate every row; the fingerprint here gives us
		// idempotent ingestion. source is already encoded via the
		// "cursor-csv:" prefix to keep cursor/cursor-agent/cursor-autocomplete
		// rows distinct from each other and from workspace rows.
		DedupKey: contentDedupKey("cursor-csv", ts, model, inputNoCache, output, cacheRead, inputCacheWrite, source, kindHint),
	}, true
}

func parseCursorCost(value string) int64 {
	v := strings.TrimSpace(value)
	v = strings.TrimPrefix(v, "$")
	v = strings.ReplaceAll(v, ",", "")
	v = strings.TrimSuffix(v, ";")
	if v == "" || v == "Included" || v == "-" || v == "NaN" {
		return 0
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0
	}
	return int64(f * 100)
}

func parseCSVRows(text string) [][]string {
	var rows [][]string
	var field strings.Builder
	var row []string
	inQuotes := false

	for i := 0; i < len(text); i++ {
		c := text[i]
		if inQuotes {
			if c == '"' {
				if i+1 < len(text) && text[i+1] == '"' {
					field.WriteByte('"')
					i++
				} else {
					inQuotes = false
				}
			} else {
				field.WriteByte(c)
			}
		} else {
			switch c {
			case '"':
				inQuotes = true
			case ',':
				row = append(row, field.String())
				field.Reset()
			case '\r':
				// skip
			case '\n':
				row = append(row, field.String())
				rows = append(rows, row)
				field.Reset()
				row = nil
			default:
				field.WriteByte(c)
			}
		}
	}
	if field.Len() > 0 || len(row) > 0 {
		row = append(row, field.String())
		rows = append(rows, row)
	}
	return rows
}

func parseCSVDate(value string) time.Time {
	v := strings.TrimSpace(value)
	if v == "" {
		return time.Time{}
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t.UTC()
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC()
	}
	return time.Time{}
}

func csvInt(value string) int64 {
	v := strings.TrimSpace(strings.ReplaceAll(value, ",", ""))
	if v == "" {
		return 0
	}
	n, _ := strconv.ParseInt(v, 10, 64)
	return n
}

func safeIdx(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return row[idx]
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
