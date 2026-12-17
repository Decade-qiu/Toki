package domain

import "time"

const QuotaCacheSchemaVersion = 1

const (
	QuotaStatusAvailable     = "available"
	QuotaStatusNotConfigured = "not_configured"
	QuotaStatusNotRunning    = "not_running"
	QuotaStatusUnsupported   = "unsupported"
	QuotaStatusError         = "error"
)

type QuotaCard struct {
	Provider          string        `json:"provider"`
	DisplayName       string        `json:"display_name"`
	Status            string        `json:"status"`
	Plan              string        `json:"plan,omitempty"`
	Source            string        `json:"source,omitempty"`
	SourceState       string        `json:"source_state,omitempty"`
	Account           string        `json:"account,omitempty"`
	Detail            string        `json:"detail,omitempty"`
	Beta              bool          `json:"beta,omitempty"`
	UnsupportedReason string        `json:"unsupported_reason,omitempty"`
	FetchedAt         *time.Time    `json:"fetched_at,omitempty"`
	ExpiresAt         *time.Time    `json:"expires_at,omitempty"`
	Stale             bool          `json:"stale,omitempty"`
	Quotas            []QuotaWindow `json:"quotas"`
}

type QuotaWindow struct {
	Key              string     `json:"key"`
	Label            string     `json:"label"`
	UsedPercent      float64    `json:"used_percent"`
	RemainingPercent float64    `json:"remaining_percent"`
	ResetsAt         *time.Time `json:"resets_at,omitempty"`
	Stale            bool       `json:"stale,omitempty"`
	Source           string     `json:"source,omitempty"`
	SourceState      string     `json:"source_state,omitempty"`
	FetchedAt        *time.Time `json:"fetched_at,omitempty"`
	AgeSeconds       int        `json:"age_seconds,omitempty"`
	Trend            []float64  `json:"trend,omitempty"`
}
