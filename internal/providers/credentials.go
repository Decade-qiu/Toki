package providers

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const ProviderCredentialsSchemaVersion = 1

type ProviderCredentialsFile struct {
	SchemaVersion int                           `json:"schema_version"`
	Providers     map[string]ProviderCredential `json:"providers"`
}

// ProviderCredential holds optional user-supplied secrets and connection
// overrides stored in ~/Library/Application Support/Decade/provider-credentials.json (0600).
// Values are never logged or copied into snapshot-cache.json or quota-cache.json.
type ProviderCredential struct {
	APIKey       string            `json:"api_key,omitempty"`
	Token        string            `json:"token,omitempty"`
	Cookie       string            `json:"cookie,omitempty"`
	Region       string            `json:"region,omitempty"`
	Organization string            `json:"organization,omitempty"`
	Project      string            `json:"project,omitempty"`
	BaseURL      string            `json:"base_url,omitempty"`
	CSRFToken    string            `json:"csrf_token,omitempty"`
	Headers      map[string]string `json:"headers,omitempty"`
}

func (c ProviderCredential) Secret() string {
	if v := strings.TrimSpace(c.APIKey); v != "" {
		return v
	}
	return strings.TrimSpace(c.Token)
}

func (c ProviderCredential) HeaderValue(name string) string {
	for k, v := range c.Headers {
		if strings.EqualFold(strings.TrimSpace(k), name) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

type CredentialStore struct {
	path string
}

func NewCredentialStore(path string) *CredentialStore {
	return &CredentialStore{path: strings.TrimSpace(path)}
}

// Get reloads the credentials file on demand so updates made in Settings take
// effect on the next refresh without restarting anything.
func (s *CredentialStore) Get(providerID string) ProviderCredential {
	if s == nil || s.path == "" {
		return ProviderCredential{}
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return ProviderCredential{}
	}
	var file ProviderCredentialsFile
	if err := json.Unmarshal(data, &file); err != nil || len(file.Providers) == 0 {
		return ProviderCredential{}
	}
	target := canonicalProviderKey(providerID)
	if cred, ok := file.Providers[providerID]; ok {
		return cred
	}
	if cred, ok := file.Providers[target]; ok {
		return cred
	}
	for k, cred := range file.Providers {
		if canonicalProviderKey(k) == target {
			return cred
		}
	}
	return ProviderCredential{}
}

func canonicalProviderKey(id string) string {
	key := strings.ToLower(strings.TrimSpace(id))
	switch key {
	case "claude", "claude-code":
		return "claude_code"
	case "kimi", "kimi-code":
		return "kimi_code"
	default:
		return strings.ReplaceAll(key, "-", "_")
	}
}

func applyCustomHeaders(req *http.Request, headers map[string]string) {
	if req == nil || len(headers) == 0 {
		return
	}
	for rawKey, rawVal := range headers {
		key := strings.TrimSpace(rawKey)
		val := strings.TrimSpace(rawVal)
		if key == "" || val == "" {
			continue
		}
		if strings.ContainsAny(key, "\r\n:") || strings.ContainsAny(val, "\r\n") {
			continue
		}
		if strings.EqualFold(key, "host") {
			continue
		}
		req.Header.Set(key, val)
	}
}

func validateLoopbackBaseURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("empty loopback base URL")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("unsupported scheme %q", parsed.Scheme)
	}
	host := strings.ToLower(parsed.Hostname())
	switch host {
	case "127.0.0.1", "localhost", "::1":
	default:
		return nil, fmt.Errorf("host %q is not loopback", host)
	}
	if parsed.Port() == "" {
		return nil, errors.New("loopback base URL must specify a port")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed, nil
}

func newLoopbackHTTPClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, _, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				switch strings.ToLower(host) {
				case "127.0.0.1", "localhost", "::1":
				default:
					return nil, fmt.Errorf("refusing non-loopback connection to %q", host)
				}
				return dialer.DialContext(ctx, network, addr)
			},
			// Local IDE language servers typically present self-signed loopback certs.
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true, //nolint:gosec // DialContext strictly limits connections to loopback.
			},
		},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func parseFlexibleTime(raw string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}

func unixAutoReset(value int64) *time.Time {
	if value <= 0 {
		return nil
	}
	// Values >= 1e12 are Unix milliseconds; smaller values are Unix seconds.
	if value >= 1_000_000_000_000 {
		t := time.UnixMilli(value).UTC()
		return &t
	}
	t := time.Unix(value, 0).UTC()
	return &t
}
