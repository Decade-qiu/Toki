package pricing

import (
	"math"
	"strings"
)

// ModelPrice is one row of the price table. Patterns are matched as
// case-insensitive substrings after trimming a trailing SQL wildcard; the
// longest matching pattern wins, and ties break on the raw pattern in
// ascending order.
type ModelPrice struct {
	Pattern       string
	DisplayName   string
	Family        string
	Input         float64
	Output        float64
	CacheRead     float64
	CacheCreation float64
	Reasoning     float64
}

// catalog is ordered for readability only; Match sorts out precedence itself.
var catalog = []ModelPrice{
	// Anthropic legacy families.
	{Pattern: "claude-3-5-sonnet%", DisplayName: "Claude 3.5 Sonnet", Family: "anthropic", Input: 3, Output: 15, CacheRead: 0.3, CacheCreation: 3.75, Reasoning: 15},
	{Pattern: "claude-3-5-haiku%", DisplayName: "Claude 3.5 Haiku", Family: "anthropic", Input: 0.8, Output: 4, CacheRead: 0.08, CacheCreation: 1, Reasoning: 4},
	{Pattern: "claude-3-opus%", DisplayName: "Claude 3 Opus", Family: "anthropic", Input: 15, Output: 75, CacheRead: 1.5, CacheCreation: 18.75, Reasoning: 75},
	{Pattern: "claude-sonnet-4%", DisplayName: "Claude Sonnet 4", Family: "anthropic", Input: 3, Output: 15, CacheRead: 0.3, CacheCreation: 3.75, Reasoning: 15},
	{Pattern: "claude-opus-4%", DisplayName: "Claude Opus 4", Family: "anthropic", Input: 15, Output: 75, CacheRead: 1.5, CacheCreation: 18.75, Reasoning: 75},
	{Pattern: "claude-haiku-4%", DisplayName: "Claude Haiku 4", Family: "anthropic", Input: 1, Output: 5, CacheRead: 0.1, CacheCreation: 1.25, Reasoning: 5},

	// 2026 Anthropic generations. These longer patterns intentionally beat the
	// legacy Claude 4 rows above.
	{Pattern: "claude-opus-4-5%", DisplayName: "Claude Opus 4.5", Family: "anthropic", Input: 5, Output: 25, CacheRead: 0.5, CacheCreation: 6.25, Reasoning: 25},
	{Pattern: "claude-opus-4-6%", DisplayName: "Claude Opus 4.6", Family: "anthropic", Input: 5, Output: 25, CacheRead: 0.5, CacheCreation: 6.25, Reasoning: 25},
	{Pattern: "claude-opus-4-7%", DisplayName: "Claude Opus 4.7", Family: "anthropic", Input: 5, Output: 25, CacheRead: 0.5, CacheCreation: 6.25, Reasoning: 25},
	{Pattern: "claude-opus-4-8%", DisplayName: "Claude Opus 4.8", Family: "anthropic", Input: 5, Output: 25, CacheRead: 0.5, CacheCreation: 6.25, Reasoning: 25},
	{Pattern: "claude-sonnet-4-5%", DisplayName: "Claude Sonnet 4.5", Family: "anthropic", Input: 3, Output: 15, CacheRead: 0.3, CacheCreation: 3.75, Reasoning: 15},
	{Pattern: "claude-sonnet-4-6%", DisplayName: "Claude Sonnet 4.6", Family: "anthropic", Input: 3, Output: 15, CacheRead: 0.3, CacheCreation: 3.75, Reasoning: 15},
	{Pattern: "claude-haiku-4-5%", DisplayName: "Claude Haiku 4.5", Family: "anthropic", Input: 1, Output: 5, CacheRead: 0.1, CacheCreation: 1.25, Reasoning: 5},

	// OpenAI.
	{Pattern: "gpt-4o", DisplayName: "GPT-4o", Family: "openai", Input: 2.5, Output: 10},
	{Pattern: "gpt-4o-mini", DisplayName: "GPT-4o Mini", Family: "openai", Input: 0.15, Output: 0.6},
	{Pattern: "gpt-4-turbo%", DisplayName: "GPT-4 Turbo", Family: "openai", Input: 10, Output: 30},
	{Pattern: "gpt-4.1", DisplayName: "GPT-4.1", Family: "openai", Input: 2, Output: 8},
	{Pattern: "gpt-4.1-mini", DisplayName: "GPT-4.1 Mini", Family: "openai", Input: 0.4, Output: 1.6},
	{Pattern: "gpt-4.1-nano", DisplayName: "GPT-4.1 Nano", Family: "openai", Input: 0.1, Output: 0.4},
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
	{Pattern: "o1", DisplayName: "o1", Family: "openai", Input: 15, Output: 60, Reasoning: 60},
	{Pattern: "o1-mini", DisplayName: "o1 Mini", Family: "openai", Input: 1.1, Output: 4.4, Reasoning: 4.4},
	{Pattern: "o1-pro", DisplayName: "o1 Pro", Family: "openai", Input: 150, Output: 600, Reasoning: 600},
	{Pattern: "o3", DisplayName: "o3", Family: "openai", Input: 2, Output: 8, Reasoning: 8},
	{Pattern: "o3-mini", DisplayName: "o3 Mini", Family: "openai", Input: 1.1, Output: 4.4, Reasoning: 4.4},
	{Pattern: "o4-mini", DisplayName: "o4 Mini", Family: "openai", Input: 1.1, Output: 4.4, Reasoning: 4.4},

	// Google, xAI, DeepSeek, and Moonshot.
	{Pattern: "gemini-3-pro%", DisplayName: "Gemini 3 Pro", Family: "google", Input: 2, Output: 12, CacheRead: 0.2},
	{Pattern: "gemini-3-flash%", DisplayName: "Gemini 3 Flash", Family: "google", Input: 0.5, Output: 3, CacheRead: 0.05},
	{Pattern: "gemini-2.5-pro%", DisplayName: "Gemini 2.5 Pro", Family: "google", Input: 1.25, Output: 10, CacheRead: 0.625},
	{Pattern: "gemini-2.5-flash%", DisplayName: "Gemini 2.5 Flash", Family: "google", Input: 0.15, Output: 0.6, CacheRead: 0.075},
	{Pattern: "gemini-2.0-flash%", DisplayName: "Gemini 2.0 Flash", Family: "google", Input: 0.1, Output: 0.4, CacheRead: 0.05},
	{Pattern: "grok-3%", DisplayName: "Grok 3", Family: "xai", Input: 3, Output: 15},
	{Pattern: "deepseek-v3%", DisplayName: "DeepSeek V3", Family: "deepseek", Input: 0.27, Output: 1.1},
	{Pattern: "deepseek-r1%", DisplayName: "DeepSeek R1", Family: "deepseek", Input: 0.55, Output: 2.19, Reasoning: 2.19},
	{Pattern: "kimi-k2.7-code-highspeed%", DisplayName: "Kimi K2.7 Code HighSpeed", Family: "moonshot", Input: 0.95, Output: 4, CacheRead: 0.19, Reasoning: 4},
	{Pattern: "kimi-k2.7-code%", DisplayName: "Kimi K2.7 Code", Family: "moonshot", Input: 0.95, Output: 4, CacheRead: 0.19, Reasoning: 4},
	{Pattern: "kimi-for-coding%", DisplayName: "Kimi for Coding", Family: "moonshot", Input: 0.95, Output: 4, CacheRead: 0.19, Reasoning: 4},
	{Pattern: "kimi-code%", DisplayName: "Kimi Code", Family: "moonshot", Input: 0.95, Output: 4, CacheRead: 0.19, Reasoning: 4},
}

var fallback = ModelPrice{
	DisplayName:   "Fallback",
	Family:        "other",
	Input:         3,
	Output:        15,
	CacheRead:     0.3,
	CacheCreation: 3.75,
	Reasoning:     15,
}

// Match picks the row whose pattern, minus any trailing %, is the longest
// substring of the model name. Two rows that trim to the same string would make
// the winner depend on catalog order, so the catalog must not contain such a
// pair; TestCatalogPatternsAreUnambiguous enforces that.
func Match(model string) (ModelPrice, bool) {
	lower := strings.ToLower(model)
	best := -1
	bestLength := 0
	for index, price := range catalog {
		pattern := strings.ToLower(strings.TrimRight(price.Pattern, "%"))
		if pattern == "" || !strings.Contains(lower, pattern) || len(pattern) <= bestLength {
			continue
		}
		best = index
		bestLength = len(pattern)
	}
	if best < 0 {
		return fallback, false
	}
	return catalog[best], true
}

// EstimateCostCents rounds to whole cents per half-hour bucket. Rounding here
// rather than after summing a window is what keeps a window total reproducible
// from its individual buckets.
func EstimateCostCents(model string, input, output, cached, cacheCreation, reasoning int64) int64 {
	price, _ := Match(model)
	costUSD := float64(input)/1e6*price.Input +
		float64(output)/1e6*price.Output +
		float64(cached)/1e6*price.CacheRead +
		float64(cacheCreation)/1e6*price.CacheCreation +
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
	case strings.Contains(lower, "llama"), strings.Contains(lower, "codellama"):
		return "meta"
	case strings.Contains(lower, "mistral"), strings.Contains(lower, "mixtral"):
		return "mistral"
	default:
		return "other"
	}
}
