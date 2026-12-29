package pricing

import (
	"encoding/json"
	"math"
	"os"
	"regexp"
	"strings"
	"sync"
)

// ModelPrice is one row of the price table. Patterns are matched as
// case-insensitive substrings after trimming a trailing SQL wildcard; the
// longest matching pattern wins, and ties break on the raw pattern in
// ascending order.
type ModelPrice struct {
	Pattern         string  `json:"pattern"`
	DisplayName     string  `json:"display_name,omitempty"`
	Family          string  `json:"family,omitempty"`
	Input           float64 `json:"input"`
	Output          float64 `json:"output"`
	CacheRead       float64 `json:"cache_read,omitempty"`
	CacheCreation   float64 `json:"cache_creation,omitempty"`
	CacheCreation1h float64 `json:"cache_creation_1h,omitempty"`
	Reasoning       float64 `json:"reasoning,omitempty"`
}

// catalog is ordered for readability only; Match sorts out precedence itself.
// Prices are USD per 1M tokens.
var catalog = []ModelPrice{
	// Anthropic legacy & 3.x families.
	{Pattern: "claude-3-5-sonnet%", DisplayName: "Claude 3.5 Sonnet", Family: "anthropic", Input: 3, Output: 15, CacheRead: 0.3, CacheCreation: 3.75, CacheCreation1h: 6, Reasoning: 15},
	{Pattern: "claude-3-7-sonnet%", DisplayName: "Claude 3.7 Sonnet", Family: "anthropic", Input: 3, Output: 15, CacheRead: 0.3, CacheCreation: 3.75, CacheCreation1h: 6, Reasoning: 15},
	{Pattern: "claude-3-5-haiku%", DisplayName: "Claude 3.5 Haiku", Family: "anthropic", Input: 0.8, Output: 4, CacheRead: 0.08, CacheCreation: 1, CacheCreation1h: 1.6, Reasoning: 4},
	{Pattern: "claude-3-opus%", DisplayName: "Claude 3 Opus", Family: "anthropic", Input: 15, Output: 75, CacheRead: 1.5, CacheCreation: 18.75, CacheCreation1h: 30, Reasoning: 75},
	{Pattern: "claude-sonnet-4%", DisplayName: "Claude Sonnet 4", Family: "anthropic", Input: 3, Output: 15, CacheRead: 0.3, CacheCreation: 3.75, CacheCreation1h: 6, Reasoning: 15},
	{Pattern: "claude-opus-4%", DisplayName: "Claude Opus 4", Family: "anthropic", Input: 15, Output: 75, CacheRead: 1.5, CacheCreation: 18.75, CacheCreation1h: 30, Reasoning: 75},
	{Pattern: "claude-haiku-4%", DisplayName: "Claude Haiku 4", Family: "anthropic", Input: 1, Output: 5, CacheRead: 0.1, CacheCreation: 1.25, CacheCreation1h: 2, Reasoning: 5},

	// 2026 Anthropic generations. These longer patterns intentionally beat the
	// legacy Claude 4 rows above.
	{Pattern: "claude-opus-4-5%", DisplayName: "Claude Opus 4.5", Family: "anthropic", Input: 5, Output: 25, CacheRead: 0.5, CacheCreation: 6.25, CacheCreation1h: 10, Reasoning: 25},
	{Pattern: "claude-opus-4-6%", DisplayName: "Claude Opus 4.6", Family: "anthropic", Input: 5, Output: 25, CacheRead: 0.5, CacheCreation: 6.25, CacheCreation1h: 10, Reasoning: 25},
	{Pattern: "claude-opus-4-7%", DisplayName: "Claude Opus 4.7", Family: "anthropic", Input: 5, Output: 25, CacheRead: 0.5, CacheCreation: 6.25, CacheCreation1h: 10, Reasoning: 25},
	{Pattern: "claude-opus-4-8%", DisplayName: "Claude Opus 4.8", Family: "anthropic", Input: 5, Output: 25, CacheRead: 0.5, CacheCreation: 6.25, CacheCreation1h: 10, Reasoning: 25},
	{Pattern: "claude-sonnet-4-5%", DisplayName: "Claude Sonnet 4.5", Family: "anthropic", Input: 3, Output: 15, CacheRead: 0.3, CacheCreation: 3.75, CacheCreation1h: 6, Reasoning: 15},
	{Pattern: "claude-sonnet-4-6%", DisplayName: "Claude Sonnet 4.6", Family: "anthropic", Input: 3, Output: 15, CacheRead: 0.3, CacheCreation: 3.75, CacheCreation1h: 6, Reasoning: 15},
	{Pattern: "claude-haiku-4-5%", DisplayName: "Claude Haiku 4.5", Family: "anthropic", Input: 1, Output: 5, CacheRead: 0.1, CacheCreation: 1.25, CacheCreation1h: 2, Reasoning: 5},

	// OpenAI.
	{Pattern: "gpt-4o", DisplayName: "GPT-4o", Family: "openai", Input: 2.5, Output: 10, CacheRead: 1.25},
	{Pattern: "gpt-4o-mini", DisplayName: "GPT-4o Mini", Family: "openai", Input: 0.15, Output: 0.6, CacheRead: 0.075},
	{Pattern: "gpt-4-turbo%", DisplayName: "GPT-4 Turbo", Family: "openai", Input: 10, Output: 30},
	{Pattern: "gpt-4.1", DisplayName: "GPT-4.1", Family: "openai", Input: 2, Output: 8, CacheRead: 0.5},
	{Pattern: "gpt-4.1-mini", DisplayName: "GPT-4.1 Mini", Family: "openai", Input: 0.4, Output: 1.6, CacheRead: 0.1},
	{Pattern: "gpt-4.1-nano", DisplayName: "GPT-4.1 Nano", Family: "openai", Input: 0.1, Output: 0.4, CacheRead: 0.025},
	{Pattern: "gpt-5.6-sol%", DisplayName: "GPT-5.6 Sol", Family: "openai", Input: 5, Output: 30, CacheRead: 0.5, Reasoning: 30},
	{Pattern: "gpt-5.6%", DisplayName: "GPT-5.6", Family: "openai", Input: 5, Output: 30, CacheRead: 0.5, Reasoning: 30},
	{Pattern: "gpt-5.5%", DisplayName: "GPT-5.5", Family: "openai", Input: 5, Output: 30, CacheRead: 0.5, Reasoning: 30},
	{Pattern: "gpt-5.4%", DisplayName: "GPT-5.4", Family: "openai", Input: 2.5, Output: 15, CacheRead: 0.25, Reasoning: 15},
	{Pattern: "gpt-5.3%", DisplayName: "GPT-5.3", Family: "openai", Input: 1.75, Output: 14, CacheRead: 0.175, Reasoning: 14},
	{Pattern: "gpt-5.2%", DisplayName: "GPT-5.2", Family: "openai", Input: 1.75, Output: 14, CacheRead: 0.175, Reasoning: 14},
	{Pattern: "gpt-5.1%", DisplayName: "GPT-5.1", Family: "openai", Input: 1.25, Output: 10, CacheRead: 0.125, Reasoning: 10},
	{Pattern: "gpt-5-codex%", DisplayName: "GPT-5 Codex", Family: "openai", Input: 1.25, Output: 10, CacheRead: 0.125, Reasoning: 10},
	{Pattern: "gpt-5-mini%", DisplayName: "GPT-5 Mini", Family: "openai", Input: 0.25, Output: 2, CacheRead: 0.025, Reasoning: 2},
	{Pattern: "gpt-5-nano%", DisplayName: "GPT-5 Nano", Family: "openai", Input: 0.05, Output: 0.4, CacheRead: 0.005, Reasoning: 0.4},
	{Pattern: "gpt-5%", DisplayName: "GPT-5", Family: "openai", Input: 1.25, Output: 10, CacheRead: 0.125, Reasoning: 10},
	{Pattern: "gpt-oss-120b%", DisplayName: "GPT-OSS 120B", Family: "openai", Input: 0.15, Output: 0.6, CacheRead: 0.075, Reasoning: 0.6},
	{Pattern: "o1", DisplayName: "o1", Family: "openai", Input: 15, Output: 60, CacheRead: 7.5, Reasoning: 60},
	{Pattern: "o1-mini", DisplayName: "o1 Mini", Family: "openai", Input: 1.1, Output: 4.4, CacheRead: 0.55, Reasoning: 4.4},
	{Pattern: "o1-pro", DisplayName: "o1 Pro", Family: "openai", Input: 150, Output: 600, Reasoning: 600},
	{Pattern: "o3", DisplayName: "o3", Family: "openai", Input: 2, Output: 8, CacheRead: 0.5, Reasoning: 8},
	{Pattern: "o3-mini", DisplayName: "o3 Mini", Family: "openai", Input: 1.1, Output: 4.4, CacheRead: 0.55, Reasoning: 4.4},
	{Pattern: "o4-mini", DisplayName: "o4 Mini", Family: "openai", Input: 1.1, Output: 4.4, CacheRead: 0.275, Reasoning: 4.4},

	// Google Gemini (thinking/reasoning tokens are billed at the output rate).
	{Pattern: "gemini-4%", DisplayName: "Gemini 4", Family: "google", Input: 2, Output: 12, CacheRead: 0.2, Reasoning: 12},
	{Pattern: "gemini-3.5-flash%", DisplayName: "Gemini 3.5 Flash", Family: "google", Input: 0.5, Output: 3, CacheRead: 0.05, Reasoning: 3},
	{Pattern: "gemini-3.1-pro%", DisplayName: "Gemini 3.1 Pro", Family: "google", Input: 2, Output: 12, CacheRead: 0.2, Reasoning: 12},
	{Pattern: "gemini-3-pro%", DisplayName: "Gemini 3 Pro", Family: "google", Input: 2, Output: 12, CacheRead: 0.2, Reasoning: 12},
	{Pattern: "gemini-3-flash%", DisplayName: "Gemini 3 Flash", Family: "google", Input: 0.5, Output: 3, CacheRead: 0.05, Reasoning: 3},
	{Pattern: "gemini-2.5-pro%", DisplayName: "Gemini 2.5 Pro", Family: "google", Input: 1.25, Output: 10, CacheRead: 0.3125, Reasoning: 10},
	{Pattern: "gemini-2.5-flash-lite%", DisplayName: "Gemini 2.5 Flash Lite", Family: "google", Input: 0.1, Output: 0.4, CacheRead: 0.025, Reasoning: 0.4},
	{Pattern: "gemini-2.5-flash%", DisplayName: "Gemini 2.5 Flash", Family: "google", Input: 0.3, Output: 2.5, CacheRead: 0.075, Reasoning: 2.5},
	{Pattern: "gemini-2.0-flash%", DisplayName: "Gemini 2.0 Flash", Family: "google", Input: 0.1, Output: 0.4, CacheRead: 0.025, Reasoning: 0.4},

	// xAI, DeepSeek, Moonshot, Qwen, Zhipu, MiniMax.
	{Pattern: "grok-4%", DisplayName: "Grok 4", Family: "xai", Input: 3, Output: 15, CacheRead: 0.75, Reasoning: 15},
	{Pattern: "grok-3-mini%", DisplayName: "Grok 3 Mini", Family: "xai", Input: 0.3, Output: 0.5, CacheRead: 0.075, Reasoning: 0.5},
	{Pattern: "grok-3%", DisplayName: "Grok 3", Family: "xai", Input: 3, Output: 15, CacheRead: 0.75, Reasoning: 15},
	{Pattern: "grok-code-fast%", DisplayName: "Grok Code Fast", Family: "xai", Input: 0.2, Output: 1.5, CacheRead: 0.02, Reasoning: 1.5},
	{Pattern: "deepseek-v3.2%", DisplayName: "DeepSeek V3.2", Family: "deepseek", Input: 0.28, Output: 0.42, CacheRead: 0.028, Reasoning: 0.42},
	{Pattern: "deepseek-v3.1%", DisplayName: "DeepSeek V3.1", Family: "deepseek", Input: 0.28, Output: 0.42, CacheRead: 0.028, Reasoning: 0.42},
	{Pattern: "deepseek-v3%", DisplayName: "DeepSeek V3", Family: "deepseek", Input: 0.27, Output: 1.1, CacheRead: 0.07, Reasoning: 1.1},
	{Pattern: "deepseek-chat%", DisplayName: "DeepSeek Chat", Family: "deepseek", Input: 0.28, Output: 0.42, CacheRead: 0.028, Reasoning: 0.42},
	{Pattern: "deepseek-reasoner%", DisplayName: "DeepSeek Reasoner", Family: "deepseek", Input: 0.55, Output: 2.19, CacheRead: 0.14, Reasoning: 2.19},
	{Pattern: "deepseek-r1%", DisplayName: "DeepSeek R1", Family: "deepseek", Input: 0.55, Output: 2.19, CacheRead: 0.14, Reasoning: 2.19},
	{Pattern: "deepseek-coder%", DisplayName: "DeepSeek Coder", Family: "deepseek", Input: 0.14, Output: 0.28, CacheRead: 0.014, Reasoning: 0.28},
	{Pattern: "kimi-k2.7-code-highspeed%", DisplayName: "Kimi K2.7 Code HighSpeed", Family: "moonshot", Input: 0.95, Output: 4, CacheRead: 0.19, Reasoning: 4},
	{Pattern: "kimi-k2.7-code%", DisplayName: "Kimi K2.7 Code", Family: "moonshot", Input: 0.95, Output: 4, CacheRead: 0.19, Reasoning: 4},
	{Pattern: "kimi-k2.5%", DisplayName: "Kimi K2.5", Family: "moonshot", Input: 0.6, Output: 2.5, CacheRead: 0.15, Reasoning: 2.5},
	{Pattern: "kimi-k2%", DisplayName: "Kimi K2", Family: "moonshot", Input: 0.6, Output: 2.5, CacheRead: 0.15, Reasoning: 2.5},
	{Pattern: "kimi-for-coding%", DisplayName: "Kimi for Coding", Family: "moonshot", Input: 0.95, Output: 4, CacheRead: 0.19, Reasoning: 4},
	{Pattern: "kimi-code%", DisplayName: "Kimi Code", Family: "moonshot", Input: 0.95, Output: 4, CacheRead: 0.19, Reasoning: 4},
	{Pattern: "qwen3-coder%", DisplayName: "Qwen3 Coder", Family: "qwen", Input: 0.3, Output: 1.2, CacheRead: 0.06, Reasoning: 1.2},
	{Pattern: "qwen-2.5-coder%", DisplayName: "Qwen 2.5 Coder", Family: "qwen", Input: 0.2, Output: 0.6, CacheRead: 0.05},
	{Pattern: "glm-5%", DisplayName: "GLM 5", Family: "zhipu", Input: 0.6, Output: 2.2, CacheRead: 0.11, Reasoning: 2.2},
	{Pattern: "glm-4.7%", DisplayName: "GLM 4.7", Family: "zhipu", Input: 0.6, Output: 2.2, CacheRead: 0.11, Reasoning: 2.2},
	{Pattern: "glm-4.6%", DisplayName: "GLM 4.6", Family: "zhipu", Input: 0.6, Output: 2.2, CacheRead: 0.11, Reasoning: 2.2},
	{Pattern: "glm-4.5%", DisplayName: "GLM 4.5", Family: "zhipu", Input: 0.6, Output: 2.2, CacheRead: 0.11, Reasoning: 2.2},
	{Pattern: "minimax-m2%", DisplayName: "MiniMax M2", Family: "minimax", Input: 0.3, Output: 1.2, CacheRead: 0.03, Reasoning: 1.2},
}

var fallback = ModelPrice{
	DisplayName:     "Fallback",
	Family:          "other",
	Input:           3,
	Output:          15,
	CacheRead:       0.3,
	CacheCreation:   3.75,
	CacheCreation1h: 6,
	Reasoning:       15,
}

var (
	overridesMu sync.RWMutex
	overrides   []ModelPrice
)

// LoadOverrides reads optional JSON pricing overrides (either a JSON array of
// ModelPrice rows or {"models": [...]}) so users can track custom/updated
// provider prices without rebuilding. Overrides take precedence on pattern ties.
func LoadOverrides(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var list []ModelPrice
	if err := json.Unmarshal(data, &list); err != nil {
		var wrapped struct {
			Models []ModelPrice `json:"models"`
		}
		if err2 := json.Unmarshal(data, &wrapped); err2 != nil {
			return err
		}
		list = wrapped.Models
	}
	cleaned := make([]ModelPrice, 0, len(list))
	for _, row := range list {
		if strings.TrimSpace(row.Pattern) == "" {
			continue
		}
		cleaned = append(cleaned, row)
	}
	overridesMu.Lock()
	overrides = cleaned
	overridesMu.Unlock()
	return nil
}

// ResetOverrides clears any loaded runtime pricing overrides (used by tests).
func ResetOverrides() {
	overridesMu.Lock()
	overrides = nil
	overridesMu.Unlock()
}

var claudeDotVersionRE = regexp.MustCompile(`(claude-[a-z-]+-)(\d+)\.(\d+)`)

// normalizeModelForMatch canonicalizes display-style model names (such as
// Antigravity's "Claude Opus 4.6 (Thinking)" or "Gemini 3.1 Pro (High)" and
// Droid's "Claude-Sonnet-4-[Anthropic]") so they match hyphenated catalog keys.
func normalizeModelForMatch(model string) string {
	s := strings.ToLower(strings.TrimSpace(model))
	if s == "" {
		return ""
	}
	s = strings.NewReplacer(" ", "-", "_", "-").Replace(s)
	// Antigravity also reports Gemini 4 Neon without the version.
	if s == "gemini-neon" || strings.HasPrefix(s, "gemini-neon-") {
		s = "gemini-4-neon" + strings.TrimPrefix(s, "gemini-neon")
	}
	s = claudeDotVersionRE.ReplaceAllString(s, "${1}${2}-${3}")
	return s
}

func matchInList(rows []ModelPrice, rawLower, normalized string) (ModelPrice, int, bool) {
	best := -1
	bestLength := 0
	for index, price := range rows {
		pattern := strings.ToLower(strings.TrimRight(price.Pattern, "%"))
		if pattern == "" || len(pattern) <= bestLength {
			continue
		}
		if strings.Contains(rawLower, pattern) || (normalized != rawLower && strings.Contains(normalized, pattern)) {
			best = index
			bestLength = len(pattern)
		}
	}
	if best < 0 {
		return ModelPrice{}, 0, false
	}
	return rows[best], bestLength, true
}

// Match picks the row whose pattern, minus any trailing %, is the longest
// substring of the model name. Two rows that trim to the same string would make
// the winner depend on catalog order, so the catalog must not contain such a
// pair; TestCatalogPatternsAreUnambiguous enforces that.
func Match(model string) (ModelPrice, bool) {
	lower := strings.ToLower(model)
	normalized := normalizeModelForMatch(model)

	basePrice, baseLen, baseOK := matchInList(catalog, lower, normalized)

	overridesMu.RLock()
	extra := overrides
	overridesMu.RUnlock()
	if len(extra) > 0 {
		if ovPrice, ovLen, ovOK := matchInList(extra, lower, normalized); ovOK && (!baseOK || ovLen >= baseLen) {
			return ovPrice, true
		}
	}
	if !baseOK {
		return fallback, false
	}
	return basePrice, true
}

// EstimateCostCents rounds to whole cents per half-hour bucket. Rounding here
// rather than after summing a window is what keeps a window total reproducible
// from its individual buckets.
func EstimateCostCents(model string, input, output, cached, cacheCreation, reasoning int64) int64 {
	return EstimateCostCentsWithTiers(model, input, output, cached, cacheCreation, 0, reasoning)
}

// EstimateCostCentsWithTiers prices a bucket when part of cacheCreation was
// written with a 1-hour ephemeral TTL (billed at CacheCreation1h, typically
// 2.0x input for Anthropic) rather than the default 5-minute TTL (1.25x input).
// cacheCreation1h is a subset of cacheCreation and is clamped accordingly.
func EstimateCostCentsWithTiers(model string, input, output, cached, cacheCreation, cacheCreation1h, reasoning int64) int64 {
	price, _ := Match(model)
	if cacheCreation1h < 0 {
		cacheCreation1h = 0
	}
	if cacheCreation1h > cacheCreation {
		cacheCreation1h = cacheCreation
	}
	cacheCreation5m := cacheCreation - cacheCreation1h
	cacheCreate1hRate := price.CacheCreation1h
	if cacheCreate1hRate == 0 {
		cacheCreate1hRate = price.CacheCreation
	}
	costUSD := float64(input)/1e6*price.Input +
		float64(output)/1e6*price.Output +
		float64(cached)/1e6*price.CacheRead +
		float64(cacheCreation5m)/1e6*price.CacheCreation +
		float64(cacheCreation1h)/1e6*cacheCreate1hRate +
		float64(reasoning)/1e6*price.Reasoning
	return int64(math.Round(costUSD * 100))
}

// Family classifies a model by vendor from its name alone. It deliberately
// does not consult the price catalog: the catalog's family column is only a
// label on the matched row, and letting it win would misfile any model whose
// name matches a pattern from a different vendor.
func Family(model string) string {
	lower := strings.ToLower(model)
	switch {
	case strings.Contains(lower, "claude"), strings.Contains(lower, "sonnet"), strings.Contains(lower, "haiku"), strings.Contains(lower, "opus"):
		return "anthropic"
	case strings.Contains(lower, "gpt"), strings.Contains(lower, "o1"), strings.Contains(lower, "o3"), strings.Contains(lower, "o4"), strings.Contains(lower, "chatgpt"):
		return "openai"
	case strings.Contains(lower, "gemini"), strings.Contains(lower, "palm"):
		return "google"
	case strings.Contains(lower, "grok"):
		return "xai"
	case strings.Contains(lower, "deepseek"):
		return "deepseek"
	case strings.Contains(lower, "kimi"), strings.Contains(lower, "moonshot"):
		return "moonshot"
	case strings.Contains(lower, "qwen"), strings.Contains(lower, "qwq"):
		return "qwen"
	case strings.Contains(lower, "glm"):
		return "zhipu"
	case strings.Contains(lower, "minimax"):
		return "minimax"
	case strings.Contains(lower, "llama"), strings.Contains(lower, "codellama"):
		return "meta"
	case strings.Contains(lower, "mistral"), strings.Contains(lower, "mixtral"):
		return "mistral"
	default:
		return "other"
	}
}
