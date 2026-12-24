// Package diagnostics writes strictly sanitized, size-rotated collector
// failure logs under the reserved logs/ directory.
//
// Privacy invariant: raw error strings, filesystem paths, URLs, credentials,
// headers, hostnames, and prompt contents are never written to disk. Only
// timestamps, command names, exit categories, safe component IDs, coarse
// error classes, and numeric HTTP status codes are recorded.
package diagnostics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/analytics"
	"github.com/decade-app/decade/internal/domain"
)

const (
	// LogFileName is the active collector diagnostics log inside LogDir.
	LogFileName = "collector.log"
	// MaxLogBytes caps the active log file before rotating to collector.log.1.
	MaxLogBytes int64 = 256 * 1024
)

var (
	httpStatusRE = regexp.MustCompile(`(?i)\b(?:http|status)\s*(?:code\s*)?[:=]?\s*([1-5][0-9]{2})\b`)
	safeIDRE     = regexp.MustCompile(`[^a-z0-9_.-]+`)
)

// Entry captures strictly sanitized metadata for a single diagnostic log line.
type Entry struct {
	Time      time.Time
	Command   string
	Exit      string
	Stage     string
	Reason    string
	Sources   []string
	Providers []string
}

// ExitName maps toki-collector exit codes to stable diagnostic labels.
func ExitName(code int) string {
	switch code {
	case 0:
		return "success"
	case 1:
		return "failed"
	case 2:
		return "partial"
	case 3:
		return "busy"
	case 4:
		return "incompatible"
	case 5:
		return "backup_failed"
	case 6:
		return "timeout"
	default:
		return "failed"
	}
}

// SanitizeCommand restricts command names to known CLI verbs.
func SanitizeCommand(command string) string {
	switch strings.TrimSpace(command) {
	case "refresh", "scan", "rebuild", "snapshot":
		return strings.TrimSpace(command)
	default:
		return "unknown"
	}
}

// SanitizeID strips any character outside lowercase [a-z0-9_.-] and truncates
// so paths or arbitrary strings can never leak through an identifier field.
func SanitizeID(raw string) string {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	cleaned = safeIDRE.ReplaceAllString(cleaned, "")
	cleaned = strings.Trim(cleaned, ".-_")
	if len(cleaned) > 48 {
		cleaned = cleaned[:48]
	}
	if cleaned == "" {
		return "unknown"
	}
	return cleaned
}

// ClassifyError maps an error value to a closed set of sanitized reason tokens.
func ClassifyError(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, fs.ErrPermission) || errors.Is(err, os.ErrPermission):
		return "permission_denied"
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, os.ErrNotExist):
		return "not_found"
	}
	reason := ClassifyErrorText(err.Error())
	if reason == "error" {
		var pathErr *os.PathError
		var syscallErr *os.SyscallError
		if errors.As(err, &pathErr) || errors.As(err, &syscallErr) {
			return "io_error"
		}
	}
	return reason
}

// ClassifyErrorText extracts only a numeric HTTP status code or a coarse error
// category from an error message without ever returning the input text.
func ClassifyErrorText(message string) string {
	text := strings.TrimSpace(message)
	if text == "" {
		return ""
	}
	if m := httpStatusRE.FindStringSubmatch(text); len(m) == 2 {
		return "http_" + m[1]
	}
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "context canceled") || strings.Contains(lower, "cancelled"):
		return "canceled"
	case strings.Contains(lower, "deadline exceeded") || strings.Contains(lower, "timed out") || strings.Contains(lower, "timeout"):
		return "timeout"
	case strings.Contains(lower, "rate limit") || strings.Contains(lower, "too many requests"):
		return "rate_limited"
	case strings.Contains(lower, "expired") || strings.Contains(lower, "unauthorized") || strings.Contains(lower, "authentication") || strings.Contains(lower, "forbidden"):
		return "auth_error"
	case strings.Contains(lower, "permission denied") || strings.Contains(lower, "operation not permitted"):
		return "permission_denied"
	case strings.Contains(lower, "no such file") || strings.Contains(lower, "not exist"):
		return "not_found"
	case strings.Contains(lower, "sqlite") || strings.Contains(lower, "database"):
		return "db_error"
	case strings.Contains(lower, "json") || strings.Contains(lower, "unmarshal") || strings.Contains(lower, "decode"):
		return "parse_error"
	case strings.Contains(lower, "busy") || strings.Contains(lower, "locked"):
		return "lock_busy"
	case strings.Contains(lower, "snapshot"):
		return "snapshot_error"
	case strings.Contains(lower, "unreachable") || strings.Contains(lower, "connection refused") || strings.Contains(lower, "no such host") || strings.Contains(lower, "network"):
		return "network_error"
	case strings.Contains(lower, "read ") || strings.Contains(lower, "write ") || strings.Contains(lower, "open ") || strings.Contains(lower, "mkdir"):
		return "io_error"
	default:
		return "error"
	}
}

// HasDegradedProviders reports whether any provider finished in a degraded or
// stale state worth recording in diagnostics.
func HasDegradedProviders(providers []analytics.RefreshProviderSummary) bool {
	for _, p := range providers {
		if isDegradedProviderStatus(p.Status, p.Stale) {
			return true
		}
	}
	return false
}

func isDegradedProviderStatus(status string, stale bool) bool {
	if stale {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "ok", "not_configured", "not_running", "unsupported":
		return false
	default:
		return true
	}
}

// SummarizeSources returns sanitized "<source>:<reason>" entries for failed sources.
func SummarizeSources(sources []analytics.RefreshSourceSummary) []string {
	var out []string
	for _, src := range sources {
		if strings.TrimSpace(src.Error) == "" {
			continue
		}
		out = append(out, SanitizeID(src.Source)+":"+ClassifyErrorText(src.Error))
	}
	return out
}

// SummarizeProviders returns sanitized "<provider>:<status>[:<reason>]" entries
// for degraded or stale providers, optionally enriching with HTTP status codes
// from the sanitized quota cards.
func SummarizeProviders(providers []analytics.RefreshProviderSummary, cards []domain.QuotaCard) []string {
	detailByProvider := make(map[string]string, len(cards))
	for _, card := range cards {
		detailByProvider[strings.ToLower(strings.TrimSpace(card.Provider))] = card.Detail
	}
	var out []string
	for _, p := range providers {
		if !isDegradedProviderStatus(p.Status, p.Stale) {
			continue
		}
		id := SanitizeID(p.Provider)
		status := SanitizeID(p.Status)
		if status == "unknown" && p.Stale {
			status = "stale"
		} else if p.Stale && status != "stale" {
			status += "_stale"
		}
		token := id + ":" + status
		if detail := detailByProvider[strings.ToLower(strings.TrimSpace(p.Provider))]; detail != "" {
			if reason := ClassifyErrorText(detail); reason != "" && reason != "error" {
				token += ":" + reason
			}
		}
		out = append(out, token)
	}
	return out
}

// ReadCachedQuotaCards loads cached quota cards (best-effort) solely to
// extract coarse status codes for degraded providers.
func ReadCachedQuotaCards(quotaFile string) []domain.QuotaCard {
	if strings.TrimSpace(quotaFile) == "" {
		return nil
	}
	data, err := os.ReadFile(quotaFile)
	if err != nil {
		return nil
	}
	var cache struct {
		Cards     []domain.QuotaCard `json:"cards"`
		Providers []domain.QuotaCard `json:"providers"`
	}
	if json.Unmarshal(data, &cache) != nil {
		return nil
	}
	if len(cache.Cards) > 0 {
		return cache.Cards
	}
	return cache.Providers
}

// Format renders a single sanitized log line without trailing newline.
func Format(entry Entry) string {
	ts := entry.Time
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	parts := []string{
		ts.UTC().Format(time.RFC3339),
		"cmd=" + SanitizeCommand(entry.Command),
		"exit=" + SanitizeID(entry.Exit),
	}
	if stage := SanitizeID(entry.Stage); entry.Stage != "" && stage != "unknown" {
		parts = append(parts, "stage="+stage)
	}
	if reason := SanitizeID(entry.Reason); entry.Reason != "" && reason != "unknown" {
		parts = append(parts, "reason="+reason)
	}
	if len(entry.Sources) > 0 {
		parts = append(parts, "sources=["+strings.Join(entry.Sources, ",")+"]")
	}
	if len(entry.Providers) > 0 {
		parts = append(parts, "providers=["+strings.Join(entry.Providers, ",")+"]")
	}
	return strings.Join(parts, " ")
}

// Append writes one sanitized entry to <logDir>/collector.log, rotating to
// collector.log.1 when the active file would exceed maxBytes.
func Append(logDir string, entry Entry, maxBytes int64) error {
	dir := strings.TrimSpace(logDir)
	if dir == "" {
		return nil
	}
	if maxBytes <= 0 {
		maxBytes = MaxLogBytes
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	line := Format(entry) + "\n"
	path := filepath.Join(dir, LogFileName)
	if info, err := os.Stat(path); err == nil && info.Size()+int64(len(line)) > maxBytes {
		backup := path + ".1"
		_ = os.Remove(backup)
		if err := os.Rename(path, backup); err != nil {
			// Best-effort fallback: truncate active file if rename failed.
			_ = os.Truncate(path, 0)
		}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	if err := file.Chmod(0o600); err != nil {
		return err
	}
	_, err = fmt.Fprint(file, line)
	return err
}
