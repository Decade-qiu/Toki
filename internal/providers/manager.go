package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

type Provider interface {
	ID() string
	Fetch(context.Context, time.Time) (domain.QuotaCard, error)
}

type quotaCacheFile struct {
	SchemaVersion int                `json:"schema_version"`
	UpdatedAt     time.Time          `json:"updated_at"`
	Cards         []domain.QuotaCard `json:"cards"`
}

type Manager struct {
	providers   []Provider
	cachePath   string
	mu          sync.RWMutex
	cards       []domain.QuotaCard
	lastSaveErr error
}

func NewManager(cachePath string, providerList ...Provider) (*Manager, error) {
	seen := make(map[string]bool, len(providerList))
	for _, provider := range providerList {
		if provider == nil || strings.TrimSpace(provider.ID()) == "" {
			return nil, fmt.Errorf("quota provider ID is required")
		}
		if seen[provider.ID()] {
			return nil, fmt.Errorf("duplicate quota provider %q", provider.ID())
		}
		seen[provider.ID()] = true
	}
	manager := &Manager{
		providers: append([]Provider(nil), providerList...),
		cachePath: cachePath,
	}
	if err := manager.load(); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return manager, nil
}

func (m *Manager) Cards() []domain.QuotaCard {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]domain.QuotaCard(nil), m.cards...)
}

// LastSaveError returns the persistence error from the most recent Refresh call, if any.
func (m *Manager) LastSaveError() error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastSaveErr
}

func (m *Manager) Refresh(ctx context.Context) []domain.QuotaCard {
	type result struct {
		card domain.QuotaCard
		err  error
	}
	results := make(chan result, len(m.providers))
	var wg sync.WaitGroup
	now := time.Now().UTC()
	for _, provider := range m.providers {
		provider := provider
		wg.Add(1)
		go func() {
			defer wg.Done()
			card, err := provider.Fetch(ctx, now)
			results <- result{card: card, err: err}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	previous := make(map[string]domain.QuotaCard)
	for _, card := range m.Cards() {
		previous[card.Provider] = card
	}
	cards := make([]domain.QuotaCard, 0, len(m.providers))
	for item := range results {
		card := item.card
		if item.err != nil {
			if cached, ok := previous[card.Provider]; ok && cached.Status == domain.QuotaStatusAvailable {
				cached.Stale = true
				cached.Detail = "Live refresh failed; showing the last local quota snapshot."
				card = cached
			} else {
				card.Status = domain.QuotaStatusError
				if card.Detail == "" {
					card.Detail = "Quota refresh failed."
				}
			}
		}
		cards = append(cards, card)
	}
	sort.Slice(cards, func(i, j int) bool {
		return cards[i].Provider < cards[j].Provider
	})

	var saveErr error
	if strings.TrimSpace(m.cachePath) != "" {
		saveErr = m.save(now, cards)
	}
	m.mu.Lock()
	m.cards = cards
	m.lastSaveErr = saveErr
	m.mu.Unlock()
	return cards
}

func (m *Manager) load() error {
	if strings.TrimSpace(m.cachePath) == "" {
		return os.ErrNotExist
	}
	file, err := os.Open(m.cachePath)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	var cache quotaCacheFile
	if err := json.NewDecoder(file).Decode(&cache); err != nil {
		return fmt.Errorf("decode quota cache: %w", err)
	}
	if cache.SchemaVersion != domain.QuotaCacheSchemaVersion {
		return fmt.Errorf("quota cache schema_version %d is unsupported", cache.SchemaVersion)
	}
	m.cards = cache.Cards
	return nil
}

func (m *Manager) save(now time.Time, cards []domain.QuotaCard) error {
	dir := filepath.Dir(m.cachePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".quota-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	committed := false
	defer func() {
		_ = temp.Close()
		if !committed {
			_ = os.Remove(tempPath)
		}
	}()
	if err := temp.Chmod(0o600); err != nil {
		return err
	}
	cache := quotaCacheFile{
		SchemaVersion: domain.QuotaCacheSchemaVersion,
		UpdatedAt:     now,
		Cards:         cards,
	}
	if err := json.NewEncoder(temp).Encode(cache); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, m.cachePath); err != nil {
		return err
	}
	committed = true
	return nil
}
