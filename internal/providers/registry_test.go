package providers

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBuildDefaultProvidersMatchesExpectedIDs(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	creds := NewCredentialStore(filepath.Join(dir, "providers.json"))
	cursorCreds := filepath.Join(dir, "cursor.json")

	providerList, err := BuildDefaultProviders(creds, DefaultOptions{
		CursorCredentialsFile: cursorCreds,
	})
	if err != nil {
		t.Fatalf("BuildDefaultProviders: %v", err)
	}

	expectedIDs := []string{
		ClaudeProviderID,
		CodexProviderID,
		PlanProviderGrok,
		PlanProviderAntiGravity,
		CursorProviderID,
		PlanProviderKimiCode,
		CopilotProviderID,
		WindsurfProviderID,
		ZedProviderID,
		OpenRouterProviderID,
		ZAIProviderID,
		TraeProviderID,
		WorkBuddyProviderID,
	}

	if len(providerList) != len(expectedIDs) {
		t.Fatalf("BuildDefaultProviders returned %d providers, want %d", len(providerList), len(expectedIDs))
	}

	seen := make(map[string]bool, len(providerList))
	gotIDs := make([]string, 0, len(providerList))
	var cursorProvider *Cursor
	for i, provider := range providerList {
		if provider == nil {
			t.Fatalf("provider at index %d is nil", i)
		}
		id := provider.ID()
		if id == "" {
			t.Fatalf("provider at index %d has empty ID", i)
		}
		if seen[id] {
			t.Fatalf("duplicate provider ID %q", id)
		}
		seen[id] = true
		gotIDs = append(gotIDs, id)
		if c, ok := provider.(*Cursor); ok {
			cursorProvider = c
		}
	}

	if !reflect.DeepEqual(gotIDs, expectedIDs) {
		t.Fatalf("provider IDs = %v, want %v", gotIDs, expectedIDs)
	}

	if cursorProvider == nil {
		t.Fatal("expected Cursor provider in default provider list")
	}
	if cursorProvider.credentialsFile != cursorCreds {
		t.Fatalf("Cursor credentialsFile = %q, want %q", cursorProvider.credentialsFile, cursorCreds)
	}
	if cursorProvider.creds != creds {
		t.Fatal("Cursor provider did not receive shared CredentialStore")
	}

	if _, err := NewManager(filepath.Join(dir, "quota-cache.json"), providerList...); err != nil {
		t.Fatalf("NewManager with default providers failed: %v", err)
	}
}

func TestBuildProvidersPropagatesErrorAndShortCircuits(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("builder failed")
	thirdCalled := false

	got, err := buildProviders([]func() (Provider, error){
		func() (Provider, error) { return staticQuotaProvider{id: "first"}, nil },
		func() (Provider, error) { return nil, wantErr },
		func() (Provider, error) {
			thirdCalled = true
			return staticQuotaProvider{id: "third"}, nil
		},
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("buildProviders err = %v, want %v", err, wantErr)
	}
	if got != nil {
		t.Fatalf("buildProviders returned %v on error, want nil", got)
	}
	if thirdCalled {
		t.Fatal("buildProviders should stop after the first failing builder")
	}
}
