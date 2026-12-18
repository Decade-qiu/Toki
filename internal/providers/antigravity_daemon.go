package providers

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

type antigravityDaemonDescriptor struct {
	PID       int    `json:"pid"`
	HTTPSPort int    `json:"httpsPort"`
	HTTPPort  int    `json:"httpPort"`
	CSRFToken string `json:"csrfToken"`
}

func antigravityDaemonConnections(ctx context.Context, dir, processList string, uid int, portFinder func(context.Context, int) []int) []antigravityConnectionCandidate {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	active := make(map[int]bool)
	for _, line := range strings.Split(processList, "\n") {
		owner, pid, command, ok := parsePSProcessLine(line)
		if !ok || owner != uid {
			continue
		}
		executable, _, _ := strings.Cut(command, " --")
		executable = strings.ToLower(strings.Trim(executable, `"'`))
		if strings.HasSuffix(executable, "/antigravity.app/contents/resources/bin/language_server") || isAntigravityCLIProcess(command) {
			active[pid] = true
		}
	}

	var candidates []antigravityConnectionCandidate
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "hub_") || !strings.HasSuffix(name, ".json") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || info.Size() > 4096 {
			continue
		}
		owner, ok := info.Sys().(*syscall.Stat_t)
		if !ok || int(owner.Uid) != uid {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var hub antigravityDaemonDescriptor
		if json.Unmarshal(raw, &hub) != nil || !active[hub.PID] || hub.CSRFToken == "" {
			continue
		}
		validHTTPS := hub.HTTPSPort >= 1 && hub.HTTPSPort <= 65535
		validHTTP := hub.HTTPPort >= 1 && hub.HTTPPort <= 65535
		if !validHTTPS && !validHTTP {
			continue
		}
		// Stale descriptors can outlive a process. Check that the port
		// still belongs to that process before sending its local credential.
		ports := portFinder(ctx, hub.PID)
		if validHTTPS && slices.Contains(ports, hub.HTTPSPort) {
			candidates = append(candidates, antigravityConnectionCandidate{
				Port: hub.HTTPSPort, CSRFToken: hub.CSRFToken, HTTPSOnly: true,
			})
		}
		if validHTTP && slices.Contains(ports, hub.HTTPPort) {
			candidates = append(candidates, antigravityConnectionCandidate{
				Port: hub.HTTPPort, CSRFToken: hub.CSRFToken, HTTPOnly: true,
			})
		}
	}
	return candidates
}

type antigravityQuotaSummaryResponse struct {
	Response struct {
		Groups []antigravitySummaryGroup `json:"groups"`
	} `json:"response"`
}

type antigravitySummaryGroup struct {
	DisplayName string                     `json:"displayName"`
	Buckets     []antigravitySummaryBucket `json:"buckets"`
}

type antigravitySummaryBucket struct {
	ID                string   `json:"bucketId"`
	DisplayName       string   `json:"displayName"`
	Window            string   `json:"window"`
	Disabled          bool     `json:"disabled"`
	ResetTime         string   `json:"resetTime"`
	RemainingFraction *float64 `json:"remainingFraction"`
	Remaining         struct {
		Fraction *float64 `json:"remainingFraction"`
	} `json:"remaining"`
}

func (summary antigravityQuotaSummaryResponse) quotas() []MenubarPlanQuota {
	var quotas []MenubarPlanQuota
	seen := make(map[string]bool)
	for _, group := range summary.Response.Groups {
		name := strings.TrimSpace(group.DisplayName)
		switch strings.ToLower(name) {
		case "gemini models":
			name = "Gemini"
		case "claude and gpt models":
			name = "Claude + GPT"
		}
		for _, bucket := range group.Buckets {
			key := strings.TrimSpace(bucket.ID)
			if key == "" || bucket.Disabled || seen[key] {
				continue
			}
			remaining := bucket.RemainingFraction
			if remaining == nil {
				remaining = bucket.Remaining.Fraction
			}
			reset, resetErr := time.Parse(time.RFC3339, bucket.ResetTime)
			fraction := 0.0
			if remaining != nil {
				fraction = *remaining
			} else if resetErr != nil {
				// The server omits the Proto3 zero value when a bucket is
				// exhausted. Without a reset time, an omitted value is unknown.
				continue
			}
			if fraction < 0 || fraction > 1 {
				continue
			}
			window := bucket.DisplayName
			switch bucket.Window {
			case "weekly":
				window = "7d"
			case "5h":
				window = "5h"
			}
			label := strings.TrimSpace(name + " " + window)
			if label == "" {
				label = key
			}
			quota := MenubarPlanQuota{
				Key: key, Label: label,
				RemainingPercent: fraction * 100, UsedPercent: (1 - fraction) * 100,
			}
			if resetErr == nil {
				quota.ResetsAt = reset.Format(time.RFC3339)
			}
			quotas = append(quotas, safeNormalizeQuota(quota))
			seen[key] = true
		}
	}
	return quotas
}
