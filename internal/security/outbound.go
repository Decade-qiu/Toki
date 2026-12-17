package security

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

type AllowlistTransport struct {
	allowed map[string]bool
	base    http.RoundTripper
}

func NewAllowlistClient(timeout time.Duration, hosts ...string) (*http.Client, error) {
	allowed := make(map[string]bool, len(hosts))
	for _, rawHost := range hosts {
		host := canonicalHost(rawHost)
		if host == "" {
			return nil, errors.New("outbound allowlist contains an empty host")
		}
		allowed[host] = true
	}
	if len(allowed) == 0 {
		return nil, errors.New("at least one outbound host is required")
	}

	transport := &AllowlistTransport{
		allowed: allowed,
		base: &http.Transport{
			Proxy:                 proxyForRequest,
			ResponseHeaderTimeout: 6 * time.Second,
			TLSHandshakeTimeout:   4 * time.Second,
			IdleConnTimeout:       30 * time.Second,
			MaxIdleConnsPerHost:   2,
		},
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(request *http.Request, _ []*http.Request) error {
			if !transport.IsAllowed(request.URL.Hostname()) {
				return fmt.Errorf("redirect host %q is not in the outbound allowlist", request.URL.Hostname())
			}
			return nil
		},
	}
	return client, nil
}

func (t *AllowlistTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request == nil || request.URL == nil {
		return nil, errors.New("outbound request URL is required")
	}
	if request.URL.Scheme != "https" {
		return nil, fmt.Errorf("outbound scheme %q is not allowed", request.URL.Scheme)
	}
	if !t.IsAllowed(request.URL.Hostname()) {
		return nil, fmt.Errorf("outbound host %q is not in the allowlist", request.URL.Hostname())
	}
	return t.base.RoundTrip(request)
}

func (t *AllowlistTransport) IsAllowed(rawHost string) bool {
	return t.allowed[canonicalHost(rawHost)]
}

func canonicalHost(raw string) string {
	host := strings.TrimSpace(strings.ToLower(raw))
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		host = parsed
	}
	return strings.TrimSuffix(host, ".")
}
