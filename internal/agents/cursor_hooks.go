package agents

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	cursorHookBlockDelimiter          = "═══════════════════════════════════════════════════════════════════════════════════════"
	cursorHookOutputMarker            = "\n\nOUTPUT:"
	defaultCursorHookBlockBytes int64 = 1 * 1024 * 1024
)

type hooksEvent struct {
	ConversationID string   `json:"conversation_id"`
	GenerationID   string   `json:"generation_id"`
	Model          string   `json:"model"`
	InputTokens    int64    `json:"input_tokens"`
	OutputTokens   int64    `json:"output_tokens"`
	CacheReadToks  int64    `json:"cache_read_tokens"`
	CacheWriteToks int64    `json:"cache_write_tokens"`
	SessionID      string   `json:"session_id"`
	HookEventName  string   `json:"hook_event_name"`
	WorkspaceRoots []string `json:"workspace_roots"`
}

var tsRegex = regexp.MustCompile(`\[(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d+Z)\]`)

func ParseCursorHooksLogsWithOptions(opts scanOptions) (*ParseResult, error) {
	home, _ := os.UserHomeDir()

	logsDir, ok := cursorLogsDir(home)
	if !ok {
		return &ParseResult{}, nil
	}

	hookFiles, err := findHookLogFiles(logsDir)
	if err != nil {
		return &ParseResult{}, err
	}
	if len(hookFiles) == 0 {
		return &ParseResult{}, nil
	}

	if opts.FullReportStore != nil && opts.FullScan {
		seenGenerations := make(map[string]bool)
		files := make([]scanFile, 0, len(hookFiles))
		for _, fp := range hookFiles {
			path := fp
			files = append(files, scanFile{
				Path: path,
				Parse: func() (*ParseResult, error) {
					return parseHookLogFileResult(path, seenGenerations)
				},
				ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
					return nil, parseHookLogFileToSink(path, seenGenerations, sink)
				},
			})
		}
		return parseSourceFilesToFullReportStore("cursor-hooks", files, opts)
	}

	var entries []TokenEntry
	var events []SessionEvent
	seenGenerations := make(map[string]bool)

	for _, fp := range hookFiles {
		result, err := parseHookLogFileResult(fp, seenGenerations)
		if err != nil {
			return &ParseResult{Entries: entries, Events: events}, fmt.Errorf("read cursor hook log %s: %w", fp, err)
		}
		entries = append(entries, result.Entries...)
		events = append(events, result.Events...)
	}

	return &ParseResult{Entries: entries, Events: events}, nil
}

type parsedHookEvent struct {
	hooksEvent
	timestamp time.Time
}

func parseHookLogFileResult(path string, seenGenerations map[string]bool) (*ParseResult, error) {
	var entries []TokenEntry
	var events []SessionEvent
	err := parseHookLogFileWithVisitor(path, func(ev parsedHookEvent) error {
		entry, event, ok := cursorHookUsageRows(ev, seenGenerations)
		if !ok {
			return nil
		}
		entries = append(entries, entry)
		events = append(events, event)
		return nil
	})
	return &ParseResult{Entries: entries, Events: events}, err
}

func parseHookLogFileToSink(path string, seenGenerations map[string]bool, sink fullReportFileSink) error {
	return parseHookLogFileWithVisitor(path, func(ev parsedHookEvent) error {
		entry, event, ok := cursorHookUsageRows(ev, seenGenerations)
		if !ok {
			return nil
		}
		if err := sink.AddEntry(entry); err != nil {
			return err
		}
		return sink.AddEvent(event)
	})
}

func cursorHookUsageRows(ev parsedHookEvent, seenGenerations map[string]bool) (TokenEntry, SessionEvent, bool) {
	if ev.HookEventName != "afterAgentResponse" {
		return TokenEntry{}, SessionEvent{}, false
	}
	if ev.GenerationID != "" {
		if seenGenerations[ev.GenerationID] {
			return TokenEntry{}, SessionEvent{}, false
		}
		seenGenerations[ev.GenerationID] = true
	}
	if ev.InputTokens+ev.OutputTokens+ev.CacheReadToks+ev.CacheWriteToks == 0 {
		return TokenEntry{}, SessionEvent{}, false
	}

	project := "unknown"
	if len(ev.WorkspaceRoots) > 0 {
		project = filepath.Base(ev.WorkspaceRoots[0])
	}
	dedupKey := ""
	eventID := ""
	if ev.GenerationID != "" {
		dedupKey = contentDedupKey("cursor-hooks", ev.timestamp, ev.Model, ev.InputTokens, ev.OutputTokens, ev.CacheReadToks, 0, ev.GenerationID)
		eventID = "cursor-hooks:" + ev.GenerationID
	}
	return TokenEntry{
			Source:                   "cursor",
			Model:                    ev.Model,
			Project:                  project,
			Timestamp:                ev.timestamp,
			InputTokens:              ev.InputTokens,
			OutputTokens:             ev.OutputTokens,
			CachedInputTokens:        ev.CacheReadToks,
			CacheCreationInputTokens: ev.CacheWriteToks,
			DedupKey:                 dedupKey,
		}, SessionEvent{
			SessionID: ev.SessionID,
			Source:    "cursor",
			Project:   project,
			Timestamp: ev.timestamp,
			Role:      "assistant",
			EventID:   eventID,
		}, true
}

func parseHookLogFileWithVisitor(path string, visit func(parsedHookEvent) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		logf("cursor hook log skipped path=%s reason=non_regular", path)
		return nil
	}

	return parseHookLogReaderWithVisitor(f, cursorHookMaxBlockBytes(), path, visit)
}

func parseHookLogReaderWithVisitor(r io.Reader, maxBlockBytes int64, path string, visit func(parsedHookEvent) error) error {
	var block bytes.Buffer
	var lastTimestamp time.Time
	var lineNumber int64
	discardBlock := false
	ignoreBlockRemainder := false

	flushBlock := func() error {
		if discardBlock || block.Len() == 0 {
			return nil
		}
		if ev, updatedTimestamp, ok := parseHookLogBlock(block.String(), lastTimestamp); ok {
			if err := visit(ev); err != nil {
				return err
			}
			lastTimestamp = updatedTimestamp
		} else {
			lastTimestamp = updatedTimestamp
		}
		return nil
	}

	br := bufio.NewReaderSize(r, 64*1024)
	for {
		line, skipped, readErr := readBoundedLine(br, maxBlockBytes)
		if len(line) > 0 || skipped {
			lineNumber++
		}
		if skipped {
			if ignoreBlockRemainder {
				logf("cursor hook log output line skipped path=%s line=%d reason=line_too_large limit_bytes=%d", path, lineNumber, maxBlockBytes)
			} else {
				logf("cursor hook log line skipped path=%s line=%d reason=line_too_large limit_bytes=%d", path, lineNumber, maxBlockBytes)
				block.Reset()
				discardBlock = true
				ignoreBlockRemainder = false
			}
		} else if len(line) > 0 && bytes.Contains(line, []byte(cursorHookBlockDelimiter)) {
			if err := flushBlock(); err != nil {
				return err
			}
			block.Reset()
			discardBlock = false
			ignoreBlockRemainder = false
		} else if len(line) > 0 && !discardBlock && !ignoreBlockRemainder {
			reachedOutput, overflow := appendHookBlockLine(&block, line, maxBlockBytes)
			if overflow {
				logf("cursor hook log block skipped path=%s line=%d reason=block_too_large limit_bytes=%d", path, lineNumber, maxBlockBytes)
				block.Reset()
				discardBlock = true
				ignoreBlockRemainder = false
			} else if reachedOutput {
				ignoreBlockRemainder = true
			}
		}

		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return readErr
		}
	}
	return flushBlock()
}

func appendHookBlockLine(block *bytes.Buffer, line []byte, maxBlockBytes int64) (bool, bool) {
	if int64(block.Len()+len(line)) > maxBlockBytes {
		return false, true
	}
	_, _ = block.Write(line)
	if outputIdx := bytes.Index(block.Bytes(), []byte(cursorHookOutputMarker)); outputIdx >= 0 {
		block.Truncate(outputIdx)
		return true, false
	}
	return false, false
}

func parseHookLogBlock(block string, lastTimestamp time.Time) (parsedHookEvent, time.Time, bool) {
	block = strings.TrimSpace(block)
	if block == "" {
		return parsedHookEvent{}, lastTimestamp, false
	}

	if m := tsRegex.FindStringSubmatch(block); len(m) > 1 {
		if t, err := time.Parse("2006-01-02T15:04:05.000Z", m[1]); err == nil {
			lastTimestamp = t
		} else if t, err := time.Parse(time.RFC3339Nano, m[1]); err == nil {
			lastTimestamp = t
		}
	}

	if !strings.Contains(block, "afterAgentResponse") {
		return parsedHookEvent{}, lastTimestamp, false
	}

	inputIdx := strings.Index(block, "INPUT:")
	if inputIdx < 0 {
		return parsedHookEvent{}, lastTimestamp, false
	}

	jsonStart := strings.Index(block[inputIdx:], "{")
	if jsonStart < 0 {
		return parsedHookEvent{}, lastTimestamp, false
	}
	jsonStr := block[inputIdx+jsonStart:]

	outputIdx := strings.Index(jsonStr, "\n\nOUTPUT:")
	if outputIdx > 0 {
		jsonStr = jsonStr[:outputIdx]
	}

	braceDepth := 0
	endIdx := -1
	for j, ch := range jsonStr {
		if ch == '{' {
			braceDepth++
		} else if ch == '}' {
			braceDepth--
			if braceDepth == 0 {
				endIdx = j + 1
				break
			}
		}
	}
	if endIdx > 0 {
		jsonStr = jsonStr[:endIdx]
	}

	var ev hooksEvent
	if json.Unmarshal([]byte(jsonStr), &ev) != nil {
		return parsedHookEvent{}, lastTimestamp, false
	}

	ts := lastTimestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	return parsedHookEvent{
		hooksEvent: ev,
		timestamp:  ts,
	}, lastTimestamp, true
}

func cursorHookMaxBlockBytes() int64 {
	return byteLimitFromEnv("DECADE_COLLECTOR_CURSOR_HOOK_BLOCK_BYTES", defaultCursorHookBlockBytes)
}

func findHookLogFiles(logsDir string) ([]string, error) {
	var results []string
	err := filepath.Walk(logsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if strings.HasPrefix(info.Name(), "cursor.hooks.") && strings.HasSuffix(info.Name(), ".log") && info.Size() > 0 {
			results = append(results, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk cursor hook logs %s: %w", logsDir, err)
	}
	sort.Strings(results)
	return results, nil
}
