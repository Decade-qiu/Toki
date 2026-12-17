package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
)

func stageParseResultToFullReportStore(sink fullReportFileSink, result *ParseResult, source string) error {
	if result == nil {
		return nil
	}
	events := compactFullReportSessionEvents(result.Events)
	for _, entry := range result.Entries {
		if entry.Source == "" {
			entry.Source = source
		}
		if err := sink.AddEntry(entry); err != nil {
			return err
		}
	}
	for _, event := range events {
		if event.Source == "" {
			event.Source = source
		}
		if err := sink.AddEvent(event); err != nil {
			return err
		}
	}
	sessions := result.Sessions
	if sessions == nil && len(result.Events) > 0 {
		sessions = ExtractSessions(result.Events, source)
	}
	for _, session := range sessions {
		if session.Source == "" {
			session.Source = source
		}
		if err := sink.AddSession(session); err != nil {
			return err
		}
	}
	for _, edit := range result.EditLines {
		if edit.Source == "" {
			edit.Source = source
		}
		if err := sink.AddEditLine(edit); err != nil {
			return err
		}
	}
	return nil
}

func compactFullReportSessionEvents(events []SessionEvent) []SessionEvent {
	if len(events) < 2 {
		return events
	}
	compacted := make([]SessionEvent, 0, len(events))
	for _, event := range events {
		if len(compacted) > 0 &&
			compacted[len(compacted)-1].EventID != "" &&
			event.EventID != "" &&
			fullReportSessionEventEquivalent(compacted[len(compacted)-1], event) {
			continue
		}
		compacted = append(compacted, event)
	}
	return compacted
}

func fullReportSessionEventEquivalent(left, right SessionEvent) bool {
	if left.Source != right.Source ||
		left.SessionID != right.SessionID ||
		!left.Timestamp.Equal(right.Timestamp) ||
		left.Role != right.Role ||
		left.Project != right.Project ||
		left.EventID != right.EventID ||
		left.Kind != right.Kind ||
		left.Synthetic != right.Synthetic ||
		left.HandoffEligible != right.HandoffEligible ||
		left.AutonomousActivity != right.AutonomousActivity {
		return false
	}
	return slices.Equal(left.Skills, right.Skills)
}

func parseSourceFilesToFullReportStore(source string, files []scanFile, opts scanOptions) (*ParseResult, error) {
	store := opts.FullReportStore
	if store == nil {
		return nil, errors.New("full report store is unavailable")
	}
	mode := fullReportSourceModeForSource(source)
	store.markSource(source, mode.editLines, mode.autonomySupported)
	ctx := contextForScan(opts)
	seen := make(map[string]bool, len(files))
	reused := 0
	parsedCount := 0
	for _, file := range files {
		if err := checkContext(ctx); err != nil {
			return nil, err
		}
		if seen[file.Path] {
			continue
		}
		seen[file.Path] = true
		info, err := os.Stat(file.Path)
		if err != nil || info.IsDir() {
			continue
		}
		semanticVersion := fullReportParserSemanticVersionForKey(file.FullReportSemanticKey)
		current, err := store.fileCurrentWithSemanticVersion(source, file.Path, info, semanticVersion)
		if err != nil {
			return nil, err
		}
		if err := checkContext(ctx); err != nil {
			return nil, err
		}
		if current {
			reused++
			continue
		}
		sink, err := store.beginFileWithSemanticVersionWithContext(ctx, source, file.Path, info, semanticVersion)
		if err != nil {
			return nil, err
		}
		var parserState json.RawMessage
		if file.ParseStream != nil {
			parserState, err = file.ParseStream(ctx, sink)
		} else {
			var result *ParseResult
			result, err = file.Parse()
			if err == nil {
				err = stageParseResultToFullReportStore(sink, result, source)
				if result != nil {
					parserState = result.CacheState
				}
			}
		}
		if err != nil {
			if abortErr := sink.abort(); abortErr != nil {
				return nil, wrapFullReportAbortError(fmt.Errorf("%s parse failed: %s: %w", source, file.Path, err), abortErr)
			}
			return nil, fmt.Errorf("%s parse failed: %s: %w", source, file.Path, err)
		}
		if err := checkContext(ctx); err != nil {
			if abortErr := sink.abort(); abortErr != nil {
				return nil, wrapFullReportAbortError(err, abortErr)
			}
			return nil, err
		}
		if err := sink.finish(parserState); err != nil {
			if abortErr := sink.abort(); abortErr != nil {
				return nil, wrapFullReportAbortError(fmt.Errorf("%s store failed: %s: %w", source, file.Path, err), abortErr)
			}
			return nil, fmt.Errorf("%s store failed: %s: %w", source, file.Path, err)
		}
		parsedCount++
	}
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	if err := store.finishSource(source); err != nil {
		return nil, err
	}
	logf("  %-14s full report files: parsed=%d reused=%d", source, parsedCount, reused)
	return &ParseResult{fullReportStored: true, fullReportSource: source}, nil
}
