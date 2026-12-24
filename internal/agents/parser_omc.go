package agents

import (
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
