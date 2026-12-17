package agents

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const ohMyClaudeCodeSource = "oh-my-claudecode"

func ohMyClaudeCodeSessionsDir(home string) string {
	return filepath.Join(home, ".omc", "sessions")
}

func ParseOhMyClaudeCodeWithOptions(opts scanOptions) (*ParseResult, error) {
	home, _ := os.UserHomeDir()
	sessionsDir := ohMyClaudeCodeSessionsDir(home)
	if !fileExists(sessionsDir) {
		return &ParseResult{}, nil
	}

	var events []SessionEvent

	dirEntries, err := os.ReadDir(sessionsDir)
	if err != nil {
		return &ParseResult{}, err
	}
	if opts.FullReportStore != nil && opts.FullScan {
		files := make([]scanFile, 0, len(dirEntries))
		for _, dirEntry := range dirEntries {
			if dirEntry.IsDir() || filepath.Ext(dirEntry.Name()) != ".json" {
				continue
			}
			filePath := filepath.Join(sessionsDir, dirEntry.Name())
			files = append(files, scanFile{
				Path: filePath,
				Parse: func() (*ParseResult, error) {
					return parseOhMyClaudeCodeFile(filePath)
				},
				ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
					return nil, parseOhMyClaudeCodeFileToSink(filePath, sink)
				},
			})
		}
		return parseSourceFilesToFullReportStore(ohMyClaudeCodeSource, files, opts)
	}

	for _, dirEntry := range dirEntries {
		if dirEntry.IsDir() {
			continue
		}
		if filepath.Ext(dirEntry.Name()) != ".json" {
			continue
		}

		filePath := filepath.Join(sessionsDir, dirEntry.Name())
		result, err := parseOhMyClaudeCodeFile(filePath)
		if err != nil {
			continue // Skip files that can't be parsed.
		}

		events = append(events, result.Events...)
	}

	return &ParseResult{Events: events}, nil
}

type ohMyClaudeCodeSession struct {
	SessionID       string   `json:"session_id"`
	EndedAt         string   `json:"ended_at"`
	Reason          string   `json:"reason"`
	AgentsSpawned   int      `json:"agents_spawned"`
	AgentsCompleted int      `json:"agents_completed"`
	ModesUsed       []string `json:"modes_used"`
}

func parseOhMyClaudeCodeFile(path string) (*ParseResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return &ParseResult{}, err
	}

	var session ohMyClaudeCodeSession
	if err := json.Unmarshal(data, &session); err != nil {
		return &ParseResult{}, err
	}
	return ohMyClaudeCodeSessionResult(session)
}

func parseOhMyClaudeCodeFileToSink(path string, sink fullReportFileSink) error {
	f, err := openFullReportLegacyJSONFile(path, ohMyClaudeCodeSource)
	if err != nil {
		return err
	}
	defer f.Close()

	var session ohMyClaudeCodeSession
	decoder := json.NewDecoder(f)
	if err := decodeJSONObjectFieldsStrict(decoder, map[string]func(*json.Decoder) error{
		"session_id": func(dec *json.Decoder) error { return dec.Decode(&session.SessionID) },
		"ended_at":   func(dec *json.Decoder) error { return dec.Decode(&session.EndedAt) },
		"reason":     func(dec *json.Decoder) error { return dec.Decode(&session.Reason) },
		"agents_spawned": func(dec *json.Decoder) error {
			return dec.Decode(&session.AgentsSpawned)
		},
		"agents_completed": func(dec *json.Decoder) error {
			return dec.Decode(&session.AgentsCompleted)
		},
		"modes_used": func(dec *json.Decoder) error { return dec.Decode(&session.ModesUsed) },
	}); err != nil {
		return err
	}

	result, err := ohMyClaudeCodeSessionResult(session)
	if err != nil {
		return err
	}
	return stageParseResultToFullReportStore(sink, result, ohMyClaudeCodeSource)
}

func ohMyClaudeCodeSessionResult(session ohMyClaudeCodeSession) (*ParseResult, error) {
	endedAt, err := time.Parse(time.RFC3339Nano, session.EndedAt)
	if err != nil {
		return &ParseResult{}, err
	}

	startedAt := endedAt.Add(-time.Second)
	events := []SessionEvent{
		{
			SessionID: session.SessionID,
			Source:    ohMyClaudeCodeSource,
			Timestamp: startedAt,
			Role:      "user",
			Synthetic: true,
			EventID:   session.SessionID + ":user",
		},
		{
			SessionID: session.SessionID,
			Source:    ohMyClaudeCodeSource,
			Timestamp: endedAt,
			Role:      "assistant",
			EventID:   session.SessionID + ":assistant",
		},
	}

	return &ParseResult{Events: events}, nil
}
