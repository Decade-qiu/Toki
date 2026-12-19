package agents

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// Small helpers shared across parsers.

func forEachJSONLLine(path string, fn func([]byte)) error {
	return forEachJSONLLineContext(context.Background(), path, fn)
}

func forEachJSONLLineContext(ctx context.Context, path string, fn func([]byte)) error {
	return forEachJSONLLineFromContext(ctx, path, 0, fn)
}

func forEachJSONLLineFromContext(ctx context.Context, path string, offset int64, fn func([]byte)) error {
	return forEachJSONLLineUntilFromContext(ctx, path, offset, func(line []byte) bool {
		fn(line)
		return true
	})
}

func forEachJSONLLineUntil(path string, fn func([]byte) bool) error {
	return forEachJSONLLineUntilContext(context.Background(), path, fn)
}

func forEachJSONLLineUntilContext(ctx context.Context, path string, fn func([]byte) bool) error {
	return forEachJSONLLineUntilFromContext(ctx, path, 0, fn)
}

func forEachJSONLLineUntilFromContext(ctx context.Context, path string, offset int64, fn func([]byte) bool) error {
	compressed := isCompressedJSONLPath(path)
	if compressed && offset > 0 {
		return fmt.Errorf("compressed JSONL append reads are unsupported: %s", path)
	}
	if err := checkContext(ctx); err != nil {
		return err
	}

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return err
		}
	}

	var r io.Reader = f
	if isZstdJSONLPath(path) {
		dec, err := zstd.NewReader(f)
		if err != nil {
			return err
		}
		defer dec.Close()
		r = dec
	} else if isGzipJSONLPath(path) {
		dec, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer dec.Close()
		r = dec
	}

	maxLineBytes := jsonlMaxLineBytes()
	br := bufio.NewReaderSize(r, 64*1024)
	var lineNumber int64
	for {
		if err := checkContext(ctx); err != nil {
			return err
		}
		line, skipped, readErr := readBoundedLine(br, maxLineBytes)
		if len(line) > 0 || skipped {
			lineNumber++
		}
		if skipped {
			return fmt.Errorf("read JSONL %s line %d: %w (limit=%s)", path, lineNumber, errJSONLRecordTooLarge, formatBytes(maxLineBytes))
		} else if len(line) > 0 {
			line = bytes.TrimSpace(line)
			if len(line) > 0 {
				if !fn(line) {
					return nil
				}
				if err := checkContext(ctx); err != nil {
					return err
				}
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				return nil
			}
			return readErr
		}
	}
}

type byteCountingReader struct {
	reader    io.Reader
	bytesRead int64
}

func (r *byteCountingReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	r.bytesRead += int64(n)
	return n, err
}

func forEachPlainJSONLLineRange(path string, start, end int64, skipLeadingPartial bool, fn func([]byte) bool) (int64, error) {
	if isCompressedJSONLPath(path) {
		return 0, fmt.Errorf("compressed JSONL range reads are unsupported: %s", path)
	}
	if start < 0 || end < start {
		return 0, fmt.Errorf("invalid JSONL range for %s: start=%d end=%d", path, start, end)
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if start >= info.Size() || start == end {
		return 0, nil
	}
	if end > info.Size() {
		end = info.Size()
	}
	skipPartial := false
	if skipLeadingPartial && start > 0 {
		var previous [1]byte
		if _, err := f.ReadAt(previous[:], start-1); err != nil {
			return 0, err
		}
		skipPartial = previous[0] != '\n'
	}
	counter := &byteCountingReader{reader: io.NewSectionReader(f, start, end-start)}
	br := bufio.NewReaderSize(counter, 64*1024)
	maxLineBytes := jsonlMaxLineBytes()
	if skipPartial {
		if _, skipped, err := readBoundedLine(br, maxLineBytes); err != nil && err != io.EOF {
			return counter.bytesRead, err
		} else if skipped {
			return counter.bytesRead, fmt.Errorf("read JSONL %s partial line: %w (limit=%s)", path, errJSONLRecordTooLarge, formatBytes(maxLineBytes))
		}
	}
	var lineNumber int64
	for {
		line, skipped, readErr := readBoundedLine(br, maxLineBytes)
		if len(line) > 0 || skipped {
			lineNumber++
		}
		if skipped {
			return counter.bytesRead, fmt.Errorf("read JSONL %s line %d: %w (limit=%s)", path, lineNumber, errJSONLRecordTooLarge, formatBytes(maxLineBytes))
		}
		if len(line) > 0 {
			line = bytes.TrimSpace(line)
			if len(line) > 0 && !fn(line) {
				return counter.bytesRead, nil
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				return counter.bytesRead, nil
			}
			return counter.bytesRead, readErr
		}
	}
}

func jsonlMaxLineBytes() int64 {
	return byteLimitFromEnv("DECADE_COLLECTOR_JSONL_MAX_LINE_BYTES", defaultJSONLMaxLineBytes)
}

func readBoundedLine(br *bufio.Reader, maxBytes int64) ([]byte, bool, error) {
	if maxBytes <= 0 {
		maxBytes = defaultJSONLMaxLineBytes
	}
	var line []byte
	skipped := false
	for {
		fragment, err := br.ReadSlice('\n')
		if !skipped {
			if int64(len(line)+len(fragment)) > maxBytes {
				skipped = true
				line = nil
			} else if len(fragment) > 0 {
				line = append(line, fragment...)
			}
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil && err != io.EOF {
			return nil, skipped, err
		}
		return line, skipped, err
	}
}

func findJsonlFiles(dir string) []string {
	var results []string
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() && isJSONLPath(path) {
			results = append(results, path)
		}
		return nil
	})
	return results
}

func findJsonlFilesForScanOptions(dir string, opts scanOptions) []string {
	if opts.FullScan || opts.TokenWindowStart.IsZero() {
		return findJsonlFiles(dir)
	}
	var results []string
	slack := time.Hour
	if opts.FastMenubarReport {
		slack = 5 * time.Minute
	}
	since := opts.TokenWindowStart.Add(-slack)
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() || !isJSONLPath(path) {
			return nil
		}
		if info.ModTime().Before(since) {
			return nil
		}
		results = append(results, path)
		return nil
	})
	return results
}

func isJSONLPath(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".jsonl") ||
		strings.HasSuffix(lower, ".jsonl.zst") ||
		strings.HasSuffix(lower, ".jsonl.zstd") ||
		strings.HasSuffix(lower, ".jsonl.gz")
}

func isZstdJSONLPath(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".jsonl.zst") || strings.HasSuffix(lower, ".jsonl.zstd")
}

func isGzipJSONLPath(path string) bool {
	return strings.HasSuffix(strings.ToLower(path), ".jsonl.gz")
}

func isCompressedJSONLPath(path string) bool {
	return isZstdJSONLPath(path) || isGzipJSONLPath(path)
}

func trimJSONLSuffix(path string) string {
	lower := strings.ToLower(path)
	for _, suffix := range []string{".jsonl.zstd", ".jsonl.zst", ".jsonl.gz", ".jsonl"} {
		if strings.HasSuffix(lower, suffix) {
			return path[:len(path)-len(suffix)]
		}
	}
	return path
}

func extractClaudeProject(filePath, projectsDir string) string {
	rel, err := filepath.Rel(projectsDir, filePath)
	if err != nil {
		return "unknown"
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 2 {
		return "unknown"
	}
	encodedPath := parts[0]
	segments := strings.Split(encodedPath, "-")
	segments = filterEmpty(segments)
	if len(segments) == 0 {
		return "unknown"
	}
	return segments[len(segments)-1]
}

func filterEmpty(ss []string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func extractSkillsFromJSON(v interface{}) []string {
	return extractSkillsFromJSONDepth(v, 0)
}

// Codex skill *presence* and *counts* both come from genuine SKILL.md reads
// (see countCodexSkillReads / codexSkillReadRE near parseCodexFile). The earlier
// catalog text-sweep (extractCodexSkillsFromJSON over session_meta.instructions
// and user input_text) marked every AVAILABLE skill in the developer-message
// catalog rather than the ones actually used, inflating presence; it was removed
// in the 2026-06-05 skill-usage work in favor of the usage signal.

func extractSkillsFromJSONDepth(v interface{}, depth int) []string {
	if depth > 12 || v == nil {
		return nil
	}
	var out []string
	switch x := v.(type) {
	case map[string]interface{}:
		for key, value := range x {
			switch key {
			case "skill", "skill_name", "skillName", "skill_id", "skillId", "skills", "skill_names", "skillNames":
				out = mergeSkills(out, skillValues(value))
			case "additional_metadata":
				out = mergeSkills(out, extractSkillsFromEncodedMetadata(value, depth+1))
			}
		}
		for _, value := range x {
			out = mergeSkills(out, extractSkillsFromJSONDepth(value, depth+1))
		}
	case []interface{}:
		for _, item := range x {
			switch item.(type) {
			case map[string]interface{}, []interface{}:
				out = mergeSkills(out, extractSkillsFromJSONDepth(item, depth+1))
			}
		}
	}
	return out
}

func extractSkillsFromEncodedMetadata(v interface{}, depth int) []string {
	raw, ok := v.(string)
	if !ok || raw == "" {
		return nil
	}
	decoders := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	for _, decoder := range decoders {
		decoded, err := decoder.DecodeString(raw)
		if err != nil {
			continue
		}
		var obj map[string]interface{}
		if json.Unmarshal(decoded, &obj) == nil {
			return extractSkillsFromJSONDepth(obj, depth+1)
		}
	}
	return nil
}

func skillValues(v interface{}) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []string:
		return x
	case []interface{}:
		var out []string
		for _, item := range x {
			out = mergeSkills(out, skillValues(item))
		}
		return out
	case map[string]interface{}:
		if name, ok := x["name"].(string); ok {
			return []string{name}
		}
	}
	return nil
}

func jsonString(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}

func jsonInt64(m map[string]interface{}, key string) int64 {
	v, ok := m[key]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}
