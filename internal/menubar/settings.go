package menubar

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type Settings map[string]any

func (s Settings) Clone() Settings {
	data, _ := json.Marshal(s)
	var cloned Settings
	_ = json.Unmarshal(data, &cloned)
	return cloned
}

func (s Settings) String(key, fallback string) string {
	if value, ok := s[key].(string); ok && value != "" {
		return value
	}
	return fallback
}

func (s Settings) Bool(key string, fallback bool) bool {
	if value, ok := s[key].(bool); ok {
		return value
	}
	return fallback
}

type SettingsStore struct {
	path     string
	mu       sync.RWMutex
	settings Settings
}

func NewMemorySettingsStore() *SettingsStore {
	return &SettingsStore{settings: DefaultSettings()}
}

func NewSettingsStore(path string) (*SettingsStore, error) {
	if path == "" {
		return nil, errors.New("settings path is required")
	}
	store := &SettingsStore{path: path, settings: DefaultSettings()}
	data, err := os.ReadFile(path)
	if err == nil {
		var saved Settings
		if json.Unmarshal(data, &saved) == nil {
			store.settings = normalizeSettings(saved)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	return store, nil
}

func (s *SettingsStore) Get() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings.Clone()
}

func (s *SettingsStore) Put(next Settings) (Settings, error) {
	normalized := normalizeSettings(next)
	// AntiGravity's CSRF token is an operational secret. It may be used in
	// memory by a future provider adapter, but is never persisted.
	delete(normalized, "plan_antigravity_csrf_token")
	normalized["plan_antigravity_csrf_token_set"] = false
	if s.path == "" {
		s.mu.Lock()
		s.settings = normalized
		s.mu.Unlock()
		return normalized.Clone(), nil
	}
	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return nil, err
	}
	temp := s.path + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(temp, s.path); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.settings = normalized
	s.mu.Unlock()
	return normalized.Clone(), nil
}

func DefaultSettings() Settings {
	return Settings{
		"schema_version":                   14,
		"enabled":                          true,
		"width_mode":                       "short",
		"title_mode":                       "token",
		"token_short_metric":               "today_tokens",
		"token_long_metrics":               []any{"today_tokens", "seven_day_tokens"},
		"plan_value_semantics":             "remaining",
		"plan_title_show_provider":         false,
		"plan_short_selection":             map[string]any{"provider": "auto", "quota": "auto"},
		"plan_long_selections":             []any{map[string]any{"provider": "auto", "quota": "seven_day"}},
		"status_icon_heat_quota_selection": map[string]any{"provider": "auto", "quota": "auto"},
		"status_icon_heat_enabled":         false,
		"status_icon_heat_color_mode":      "theme",
		"status_icon_heat_color_scale": map[string]any{
			"low": "#34C759", "medium": "#FFCC00", "high": "#FF3B30",
		},
		"status_icon_animation_enabled": false,
		"status_icon_animation_curve": []any{
			map[string]any{"tpm": 50, "fps": 1.5},
			map[string]any{"tpm": 1057, "fps": 4.59},
			map[string]any{"tpm": 22361, "fps": 8.55},
			map[string]any{"tpm": 472871, "fps": 14.55},
			map[string]any{"tpm": 10000000, "fps": 24.0},
		},
		"provider_order":                   []any{"claude_code", "codex", "grok", "antigravity", "cursor", "kimi_code"},
		"visible_providers":                []any{"claude_code", "codex", "grok"},
		"provider_visible_base":            []any{"claude_code", "codex", "grok"},
		"provider_visibility_overrides":    map[string]any{},
		"plan_codex_live_fetch":            true,
		"plan_codex_live_fetch_consent":    true,
		"plan_cursor_live_fetch":           true,
		"plan_cursor_live_fetch_consent":   true,
		"plan_grok_live_fetch":             true,
		"plan_grok_live_fetch_consent":     true,
		"plan_kimi_live_fetch":             true,
		"plan_kimi_live_fetch_consent":     true,
		"plan_antigravity_local_discovery": true,
		"plan_claude_api_mode":             "off",
		"warning_percent":                  70,
		"critical_percent":                 90,
		"refresh_seconds":                  300,
		"theme":                            "system",
		"visual_design":                    "default",
		"visual_theme":                     "default",
		"language":                         "en",
		"home_heatmap_enabled":             true,
		"surface_mode":                     "popover",
		"launch_at_login":                  false,
		"popover_hotkey_enabled":           false,
		"popover_hotkey":                   "Cmd+Shift+K",
	}
}

func normalizeSettings(saved Settings) Settings {
	out := DefaultSettings()
	for key, value := range saved {
		out[key] = value
	}
	out["schema_version"] = 14
	out["plan_codex_live_fetch"] = true
	out["plan_codex_live_fetch_consent"] = true
	out["plan_cursor_live_fetch"] = true
	out["plan_cursor_live_fetch_consent"] = true
	out["plan_grok_live_fetch"] = true
	out["plan_grok_live_fetch_consent"] = true
	out["plan_kimi_live_fetch"] = true
	out["plan_kimi_live_fetch_consent"] = true
	out["launch_at_login"] = false
	out["refresh_seconds"] = clampInteger(out["refresh_seconds"], 30, 86400, 300)
	out["warning_percent"] = clampInteger(out["warning_percent"], 1, 99, 70)
	out["critical_percent"] = clampInteger(out["critical_percent"], 2, 100, 90)
	if out["critical_percent"].(int) <= out["warning_percent"].(int) {
		out["critical_percent"] = min(100, out["warning_percent"].(int)+1)
	}
	return out
}

func clampInteger(value any, low, high, fallback int) int {
	var number int
	switch typed := value.(type) {
	case int:
		number = typed
	case float64:
		number = int(typed)
	default:
		return fallback
	}
	if number < low {
		return low
	}
	if number > high {
		return high
	}
	return number
}

func settingString(settings Settings, key, fallback string) string {
	if value, ok := settings[key].(string); ok && value != "" {
		return value
	}
	return fallback
}

func settingBool(settings Settings, key string, fallback bool) bool {
	if value, ok := settings[key].(bool); ok {
		return value
	}
	return fallback
}
