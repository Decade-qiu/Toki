package providers

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/domain"
	"github.com/decade-app/decade/internal/security"
)

const (
	PlanProviderGrok        = "grok"
	PlanProviderAntiGravity = "antigravity"
	PlanProviderCursor      = "cursor"
	PlanProviderKimiCode    = "kimi_code"

	PlanQuotaFiveHour           = "five_hour"
	PlanQuotaSevenDay           = "seven_day"
	PlanQuotaCombined           = "combined"
	PlanQuotaGeminiPro          = "gemini_pro"
	PlanQuotaGeminiFlash        = "gemini_flash"
	PlanQuotaCursorAutoComposer = "cursor_auto_composer"
	PlanQuotaCursorAPIUsage     = "cursor_api_usage"
	PlanQuotaGrokMonthly        = "grok_monthly"
	PlanQuotaGrokOnDemand       = "grok_on_demand"

	PlanStatusSupported      = "supported"
	PlanStatusUnsupportedKey = "unsupported_api_key"
	PlanStatusNotConfigured  = "not_configured"
	PlanStatusNotRunning     = "not_running"
	PlanStatusError          = "error"

	PlanSourceStateConfirmed = "confirmed"
	PlanSourceStateEstimated = "estimated"
	PlanSourceStateStale     = "stale"
)

type PlanProviderResult struct {
	Card MenubarPlanCard
	Err  error
}

type MenubarPlanCard struct {
	Provider          string
	DisplayName       string
	Status            string
	Source            string
	SourceState       string
	FetchedAt         string
	AgeSeconds        int
	Stale             bool
	Cached            bool
	Account           string
	Plan              string
	Beta              bool
	Quotas            []MenubarPlanQuota
	Detail            string
	UnsupportedReason string
}

type MenubarPlanQuota struct {
	Key              string
	Label            string
	UsedPercent      float64
	RemainingPercent float64
	ResetsAt         string
	Stale            bool
	Source           string
	SourceState      string
	FetchedAt        string
	AgeSeconds       int
	Trend            []float64
	UsedDisplay      string
	RemainingDisplay string
}

func safeNormalizeQuota(quota MenubarPlanQuota) MenubarPlanQuota {
	quota.UsedPercent = clampPercent(quota.UsedPercent)
	quota.RemainingPercent = clampPercent(quota.RemainingPercent)
	quota.UsedDisplay = fmt.Sprintf("%d%%", int(math.Round(quota.UsedPercent)))
	quota.RemainingDisplay = fmt.Sprintf("%d%%", int(math.Round(quota.RemainingPercent)))
	return quota
}

func stampPlanCard(card MenubarPlanCard, source, sourceState string, fetchedAt, now time.Time) MenubarPlanCard {
	if card.Source == "" {
		card.Source = source
	}
	if sourceState != "" {
		card.SourceState = sourceState
	}
	if !fetchedAt.IsZero() {
		card.FetchedAt = fetchedAt.UTC().Format(time.RFC3339)
		card.AgeSeconds = max(0, int(now.Sub(fetchedAt).Seconds()))
	}
	if card.SourceState == PlanSourceStateStale {
		card.Stale = true
	}
	for index := range card.Quotas {
		quota := &card.Quotas[index]
		if quota.Source == "" {
			quota.Source = card.Source
		}
		if quota.SourceState == "" {
			quota.SourceState = card.SourceState
		}
		if quota.FetchedAt == "" && !fetchedAt.IsZero() {
			quota.FetchedAt = fetchedAt.UTC().Format(time.RFC3339)
			quota.AgeSeconds = card.AgeSeconds
		}
		if len(quota.Trend) == 0 {
			quota.Trend = []float64{quota.UsedPercent}
		}
	}
	return card
}

func redactAccountForDisplay(value string) string {
	value = strings.TrimSpace(value)
	at := strings.Index(value, "@")
	if at <= 1 {
		return value
	}
	return value[:1] + "***" + value[at:]
}

func domainCard(result PlanProviderResult) (domain.QuotaCard, error) {
	source := result.Card
	card := domain.QuotaCard{
		Provider:          source.Provider,
		DisplayName:       source.DisplayName,
		Status:            domainStatus(source.Status),
		Plan:              source.Plan,
		Source:            source.Source,
		SourceState:       source.SourceState,
		Account:           source.Account,
		Detail:            source.Detail,
		Beta:              source.Beta,
		UnsupportedReason: source.UnsupportedReason,
		Stale:             source.Stale,
		Quotas:            make([]domain.QuotaWindow, 0, len(source.Quotas)),
	}
	if parsed := parseRFC3339(source.FetchedAt); parsed != nil {
		card.FetchedAt = parsed
		expires := parsed.Add(5 * time.Minute)
		card.ExpiresAt = &expires
	}
	for _, item := range source.Quotas {
		card.Quotas = append(card.Quotas, domain.QuotaWindow{
			Key:              item.Key,
			Label:            item.Label,
			UsedPercent:      item.UsedPercent,
			RemainingPercent: item.RemainingPercent,
			ResetsAt:         parseRFC3339(item.ResetsAt),
			Stale:            item.Stale,
			Source:           item.Source,
			SourceState:      item.SourceState,
			FetchedAt:        parseRFC3339(item.FetchedAt),
			AgeSeconds:       item.AgeSeconds,
			Trend:            append([]float64(nil), item.Trend...),
		})
	}
	return card, result.Err
}

func domainStatus(status string) string {
	switch status {
	case PlanStatusSupported:
		return domain.QuotaStatusAvailable
	case PlanStatusUnsupportedKey:
		return domain.QuotaStatusUnsupported
	case PlanStatusNotRunning:
		return domain.QuotaStatusNotRunning
	case PlanStatusError:
		return domain.QuotaStatusError
	default:
		return domain.QuotaStatusNotConfigured
	}
}

func parseRFC3339(raw string) *time.Time {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	value, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil
	}
	value = value.UTC()
	return &value
}

type Grok struct {
	client *http.Client
	creds  *CredentialStore
}

func NewGrok(creds ...*CredentialStore) (*Grok, error) {
	var store *CredentialStore
	if len(creds) > 0 {
		store = creds[0]
	}
	client, err := security.NewAllowlistClient(8*time.Second, "cli-chat-proxy.grok.com")
	if err != nil {
		return nil, err
	}
	return &Grok{client: client, creds: store}, nil
}
func (g *Grok) ID() string { return PlanProviderGrok }
func (g *Grok) Fetch(ctx context.Context, now time.Time) (domain.QuotaCard, error) {
	return domainCard(loadGrokPlanWithClient(ctx, now, true, g.creds.Get(PlanProviderGrok), g.client, nil))
}

type KimiCode struct {
	client *http.Client
}

func NewKimiCode() (*KimiCode, error) {
	client, err := security.NewAllowlistClient(8*time.Second, "api.kimi.com", "auth.kimi.com")
	if err != nil {
		return nil, err
	}
	return &KimiCode{client: client}, nil
}
func (k *KimiCode) ID() string { return PlanProviderKimiCode }
func (k *KimiCode) Fetch(ctx context.Context, now time.Time) (domain.QuotaCard, error) {
	return domainCard(loadKimiCodePlanWithClient(ctx, now, true, k.client, nil))
}

type AntiGravity struct{}

func NewAntiGravity() *AntiGravity { return &AntiGravity{} }
func (a *AntiGravity) ID() string  { return PlanProviderAntiGravity }
func (a *AntiGravity) Fetch(ctx context.Context, now time.Time) (domain.QuotaCard, error) {
	return domainCard(LoadAntigravityPlanWithContext(ctx, now, AntigravityPlanOptions{LocalDiscovery: true}, nil))
}
