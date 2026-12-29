package pricing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLongestModelPatternWins(t *testing.T) {
	t.Parallel()
	price, ok := Match("cursor-claude-opus-4-8-thinking-max")
	if !ok || price.DisplayName != "Claude Opus 4.8" || price.Input != 5 || price.Output != 25 {
		t.Fatalf("unexpected price: %+v, matched=%v", price, ok)
	}
	price, ok = Match("gpt-5.6-sol-max")
	if !ok || price.DisplayName != "GPT-5.6 Sol" || price.CacheRead != 0.5 {
		t.Fatalf("unexpected GPT-5.6 price: %+v, matched=%v", price, ok)
	}
}

// GPT-5.2/5.4/5.5 were first listed at a flat $2/$8 with no cache or reasoning
// tier and later re-listed with a wildcard at metered rates. Carrying both rows
// left the winner up to catalog order, and the flat one charged a 4.1M-cached-
// token GPT-5.4 window $1.83 against the $3.85 the metered row produces. Only
// the metered listing is kept.
func TestSupersededFlatListingsAreGone(t *testing.T) {
	t.Parallel()
	for model, want := range map[string]ModelPrice{
		"gpt-5.2": {Input: 1.75, Output: 14, CacheRead: 0.175, Reasoning: 14},
		"gpt-5.4": {Input: 2.5, Output: 15, CacheRead: 0.25, Reasoning: 15},
		"gpt-5.5": {Input: 5, Output: 30, CacheRead: 0.5, Reasoning: 30},
	} {
		price, ok := Match(model)
		if !ok {
			t.Fatalf("%s did not match", model)
		}
		if price.Input != want.Input || price.Output != want.Output ||
			price.CacheRead != want.CacheRead || price.Reasoning != want.Reasoning {
			t.Fatalf("%s = %+v, want %+v", model, price, want)
		}
	}
	if price, _ := Match("gpt-5.3"); price.Input != 1.75 || price.Output != 14 {
		t.Fatalf("gpt-5.3 = %+v", price)
	}
	if price, _ := Match("gpt-5.1-codex"); price.Input != 1.25 || price.Output != 10 {
		t.Fatalf("gpt-5.1-codex = %+v", price)
	}
}

// Match breaks ties by catalog order, which is not a rate anyone chose. Two
// rows that trim to the same pattern are therefore a catalog bug, not a
// judgement call, and this keeps a future price update from reintroducing one.
func TestCatalogPatternsAreUnambiguous(t *testing.T) {
	t.Parallel()
	seen := make(map[string]string, len(catalog))
	for _, price := range catalog {
		trimmed := strings.ToLower(strings.TrimRight(price.Pattern, "%"))
		if previous, duplicate := seen[trimmed]; duplicate {
			t.Fatalf("%q and %q both trim to %q, so Match depends on catalog order", previous, price.Pattern, trimmed)
		}
		seen[trimmed] = price.Pattern
	}
}

func TestUnmatchedModelsFallBackToSonnetClassRates(t *testing.T) {
	t.Parallel()
	price, ok := Match("some-unlisted-model")
	if ok {
		t.Fatalf("expected no match, got %+v", price)
	}
	if price.Input != 3 || price.Output != 15 || price.CacheRead != 0.3 || price.CacheCreation != 3.75 || price.Reasoning != 15 {
		t.Fatalf("fallback = %+v", price)
	}
}

func TestEstimateCostRoundsPerBucket(t *testing.T) {
	t.Parallel()
	got := EstimateCostCents("gpt-5.6-sol", 1_000_000, 1_000_000, 1_000_000, 0, 1_000_000)
	if got != 6550 {
		t.Fatalf("cost cents = %d, want 6550", got)
	}
}

func TestFamilyIgnoresTheMatchedCatalogRow(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"claude-sonnet-4-5": "anthropic",
		"gpt-5.6-sol":       "openai",
		"o3-mini":           "openai",
		"gemini-3-pro":      "google",
		"grok-3":            "xai",
		"kimi-k2.7-code":    "moonshot",
		"deepseek-r1":       "deepseek",
		// Matches the `o3` price pattern but is plainly an Anthropic model.
		"claude-o3": "anthropic",
		"llama-4":   "meta",
		"whatever":  "other",
	}
	for model, want := range cases {
		if got := Family(model); got != want {
			t.Fatalf("Family(%q) = %q, want %q", model, got, want)
		}
	}
}

func TestDisplayNameAndAntigravityModelMatching(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"Claude Opus 4.6 (Thinking)":   "Claude Opus 4.6",
		"Claude Sonnet 4.6 (Thinking)": "Claude Sonnet 4.6",
		"Gemini 3.1 Pro (High)":        "Gemini 3.1 Pro",
		"Gemini 3.5 Flash (Medium)":    "Gemini 3.5 Flash",
		"Gemini Neon (XHigh)":          "Gemini 4",
		"Gemini 4 Neon (XHigh)":        "Gemini 4",
		"GPT-OSS 120B (Medium)":        "GPT-OSS 120B",
		"Claude-Sonnet-4-[Anthropic]":  "Claude Sonnet 4",
		"deepseek-reasoner":            "DeepSeek Reasoner",
		"deepseek-chat":                "DeepSeek Chat",
	}
	for model, wantDisplay := range cases {
		price, ok := Match(model)
		if !ok {
			t.Fatalf("Match(%q) fell back to default; expected %q", model, wantDisplay)
		}
		if price.DisplayName != wantDisplay {
			t.Fatalf("Match(%q) = %q, want %q", model, price.DisplayName, wantDisplay)
		}
	}
}

func TestGeminiReasoningAndCachePricing(t *testing.T) {
	t.Parallel()
	for _, model := range []string{"gemini-2.5-pro", "gemini-2.5-flash", "gemini-3-pro", "gemini-3-flash"} {
		price, ok := Match(model)
		if !ok {
			t.Fatalf("Match(%q) failed", model)
		}
		if price.Reasoning <= 0 || price.Reasoning != price.Output {
			t.Fatalf("%s reasoning=%v output=%v; expected reasoning == output > 0", model, price.Reasoning, price.Output)
		}
	}
	// 1M Gemini 2.5 Pro thoughts tokens must cost $10.00 (1000 cents), not $0.
	if got := EstimateCostCents("gemini-2.5-pro", 0, 0, 0, 0, 1_000_000); got != 1000 {
		t.Fatalf("gemini-2.5-pro 1M reasoning cost = %d cents, want 1000", got)
	}
}

func TestCacheCreation1hTierPricing(t *testing.T) {
	t.Parallel()
	// Claude Sonnet 4.5: 5m cache write = $3.75/M, 1h cache write = $6.00/M.
	// Total 2M cache creation: 1M 5m + 1M 1h => $9.75 => 975 cents.
	got := EstimateCostCentsWithTiers("claude-sonnet-4-5", 0, 0, 0, 2_000_000, 1_000_000, 0)
	if got != 975 {
		t.Fatalf("tiered cache creation cost = %d cents, want 975", got)
	}
}

func TestLoadPricingOverrides(t *testing.T) {
	t.Cleanup(ResetOverrides)
	path := filepath.Join(t.TempDir(), "pricing-overrides.json")
	raw := `[{"pattern":"custom-coder%","display_name":"Custom Coder","family":"other","input":1.5,"output":6.0,"cache_read":0.15,"reasoning":6.0}]`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := LoadOverrides(path); err != nil {
		t.Fatal(err)
	}
	price, ok := Match("custom-coder-v2")
	if !ok || price.DisplayName != "Custom Coder" || price.Input != 1.5 || price.Output != 6.0 {
		t.Fatalf("override match failed: %+v ok=%v", price, ok)
	}
}
