package menubar

import (
	"fmt"
	"math"
	"strings"
)

type planTitleSelection struct {
	provider string
	quota    string
}

func parsePlanTitleSelection(raw any) planTitleSelection {
	selection, _ := raw.(map[string]any)
	return planTitleSelection{
		provider: providerID(settingString(selection, "provider", "auto")),
		quota:    titleQuotaKey(settingString(selection, "quota", "auto")),
	}
}

func planTitleSelections(settings Settings) []planTitleSelection {
	short := parsePlanTitleSelection(settings["plan_short_selection"])
	long, hasLongSelections := settings["plan_long_selections"].([]any)
	if settingString(settings, "width_mode", "short") != "long" || !hasLongSelections {
		return []planTitleSelection{short}
	}

	limit := 3
	if settingString(settings, "title_mode", "plan") == "combined" {
		limit = 1
	}
	var selections []planTitleSelection
	for _, item := range long {
		if selection := parsePlanTitleSelection(item); selection.quota != "auto" {
			selections = append(selections, selection)
			if len(selections) == limit {
				break
			}
		}
	}
	if len(selections) == 0 && len(long) > 0 {
		return []planTitleSelection{short}
	}
	return selections
}

func buildPlanTitle(plans []PlanCard, settings Settings) string {
	visible, ok := settings["visible_providers"].([]any)
	if !ok {
		visible = []any{"claude_code", "codex", "grok"}
	}
	visibleProviders := make(map[string]bool, len(visible))
	for _, item := range visible {
		if name, ok := item.(string); ok {
			visibleProviders[providerID(name)] = true
		}
	}

	useSpent := settingString(settings, "plan_value_semantics", "remaining") == "used"
	showProvider := settingBool(settings, "plan_title_show_provider", false)
	var parts []string
	for _, selection := range planTitleSelections(settings) {
		plan, quota := findTitleQuota(plans, visibleProviders, selection)
		if quota == nil {
			continue
		}
		value := quota.RemainingPercent
		if useSpent {
			value = quota.UsedPercent
		}
		part := fmt.Sprintf("%d%%", int(math.Round(value)))
		if showProvider && plan.DisplayName != "" {
			part = plan.DisplayName + " " + part
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, " · ")
}

func findTitleQuota(plans []PlanCard, visible map[string]bool, selection planTitleSelection) (*PlanCard, *PlanQuota) {
	var bestPlan *PlanCard
	var bestQuota *PlanQuota
	for i := range plans {
		plan := &plans[i]
		if plan.Status != "supported" {
			continue
		}
		if selection.provider == "auto" {
			if !visible[plan.Provider] {
				continue
			}
		} else if plan.Provider != selection.provider {
			continue
		}

		for j := range plan.Quotas {
			quota := &plan.Quotas[j]
			key := titleQuotaKey(quota.Key)
			if !titleQuotaMatches(plan.Provider, key, selection.quota) {
				continue
			}
			if bestQuota == nil || quota.UsedPercent > bestQuota.UsedPercent ||
				(quota.UsedPercent == bestQuota.UsedPercent && quota.RemainingPercent < bestQuota.RemainingPercent) {
				bestPlan, bestQuota = plan, quota
			}
		}
	}
	return bestPlan, bestQuota
}

func titleQuotaKey(key string) string {
	switch key = strings.TrimSpace(key); key {
	case "weekly", "usage_weekly", "tmux_usage_weekly":
		return "seven_day"
	case "usage_5hour", "tmux_usage_5hour":
		return "five_hour"
	default:
		return key
	}
}

func titleQuotaMatches(provider, key, selection string) bool {
	switch provider {
	case "claude_code", "codex":
		if key != "five_hour" && key != "seven_day" {
			return false
		}
	default:
		if key == "" || key == "code_review" {
			return false
		}
	}
	if selection == "auto" || key == selection {
		return true
	}
	if provider != "antigravity" {
		return false
	}
	switch selection {
	case "seven_day":
		return strings.HasSuffix(key, "-weekly")
	case "five_hour":
		return strings.HasSuffix(key, "-5h")
	case "gemini_pro", "gemini_flash":
		return key == "gemini-weekly" || key == "gemini-5h"
	case "combined":
		return key == "3p-weekly" || key == "3p-5h"
	default:
		return false
	}
}
