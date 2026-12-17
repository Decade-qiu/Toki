package agents

import (
	"encoding/json"
	"os"
)

// CursorCredentials stores a manually-entered Cursor session token.
type CursorCredentials struct {
	SessionToken string `json:"sessionToken"`
	Label        string `json:"label,omitempty"`
	CreatedAt    string `json:"createdAt"`
}

type CursorCredentialsStore struct {
	Version  int                          `json:"version"`
	Active   string                       `json:"activeAccountId"`
	Accounts map[string]CursorCredentials `json:"accounts"`
}

func cursorCredentialsPath() string {
	if statePaths.cursorCredentials != "" {
		return statePaths.cursorCredentials
	}
	return statePath("cursor-credentials.json")
}

func loadCursorCredentials() (*CursorCredentialsStore, error) {
	data, err := os.ReadFile(cursorCredentialsPath())
	if err != nil {
		return nil, err
	}
	var store CursorCredentialsStore
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, err
	}
	if store.Accounts == nil {
		store.Accounts = make(map[string]CursorCredentials)
	}
	return &store, nil
}

// resolveCursorToken returns a Cursor session token, trying:
// 1. Auto-read from SQLite state.vscdb
// 2. Cursor Agent auth.json (~/.config/cursor/auth.json)
// 3. Manual credentials store
func resolveCursorToken(cfg *Config) string {
	var token string

	if fileExists(cfg.StateDBPath) {
		reader := NewCursorReader(cfg.StateDBPath)
		if t, err := reader.ReadAccessToken(); err == nil && t != "" {
			token = t
		}
	}

	if token == "" {
		if t, ok := readCursorAgentAuth(); ok {
			token = t
		}
	}

	if token == "" {
		store, err := loadCursorCredentials()
		if err == nil && len(store.Accounts) > 0 {
			if cred, ok := store.Accounts[store.Active]; ok && cred.SessionToken != "" {
				token = cred.SessionToken
			} else {
				for _, cred := range store.Accounts {
					if cred.SessionToken != "" {
						token = cred.SessionToken
						break
					}
				}
			}
		}
	}

	if token == "" {
		return ""
	}
	return normalizeCursorSessionToken(token)
}
