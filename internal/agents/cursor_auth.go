package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type cursorAgentAuthFile struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

func cursorAgentAuthPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "cursor", "auth.json")
}

// readCursorAgentAuth loads Cursor Agent / CLI credentials from ~/.config/cursor/auth.json.
func readCursorAgentAuth() (string, bool) {
	data, err := os.ReadFile(cursorAgentAuthPath())
	if err != nil {
		return "", false
	}
	var auth cursorAgentAuthFile
	if err := json.Unmarshal(data, &auth); err != nil || strings.TrimSpace(auth.AccessToken) == "" {
		return "", false
	}
	return normalizeCursorSessionToken(auth.AccessToken), true
}

// extractCursorJWT returns the JWT portion from a Cursor session token value.
func extractCursorJWT(token string) string {
	token = strings.TrimSpace(strings.ReplaceAll(token, "%3A%3A", "::"))
	if idx := strings.Index(token, "::"); idx > 0 {
		return strings.TrimSpace(token[idx+2:])
	}
	if strings.Count(token, ".") >= 2 {
		return token
	}
	return ""
}

// normalizeCursorSessionToken converts Cursor auth material into a WorkosCursorSessionToken cookie value.
// Bare JWTs from state.vscdb or auth.json are prefixed with sub::; full browser cookies are left intact.
func normalizeCursorSessionToken(token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return ""
	}
	token = strings.ReplaceAll(token, "%3A%3A", "::")
	if strings.Contains(token, "::") {
		return token
	}
	jwt := extractCursorJWT(token)
	if jwt == "" {
		return token
	}
	if sub := decodeJwtSub(jwt); sub != "" {
		return sub + "::" + jwt
	}
	return jwt
}

// cursorSessionCookieValues returns cookie values to try, best-first.
func cursorSessionCookieValues(token string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}

	normalized := normalizeCursorSessionToken(token)
	add(normalized)

	raw := strings.TrimSpace(strings.ReplaceAll(token, "%3A%3A", "::"))
	if raw != normalized {
		add(raw)
	}

	jwt := extractCursorJWT(normalized)
	if jwt != "" {
		if sub := decodeJwtSub(jwt); sub != "" {
			add(sub + "::" + jwt)
		}
		add(jwt)
	}
	return out
}
