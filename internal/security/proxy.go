package security

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Provider hosts are not always reachable directly. When macOS is configured
// with a system proxy, a GUI launch is the only thing the user ever sees, and
// a GUI launch inherits no shell environment, so the standard environment
// variables are empty and the request simply times out. Reading the system
// configuration is what makes the app agree with the browser sitting next to
// it.
//
// Proxying does not widen what a provider request exposes. For an HTTPS
// destination the proxy is handed a CONNECT for host:port and nothing else;
// TLS still terminates at the provider under normal certificate verification,
// so the access token and the response stay opaque to the proxy. The
// destination allowlist is enforced separately, against the request URL, and
// is unaffected by how the connection is routed.

const (
	scutilPath         = "/usr/sbin/scutil"
	systemProxyTTL     = 30 * time.Second
	systemProxyTimeout = 2 * time.Second
)

type systemProxy struct {
	httpsProxy *url.URL
	exceptions []string
}

var (
	systemProxyMu      sync.Mutex
	systemProxyCache   systemProxy
	systemProxyExpires time.Time
	// Overridden by tests so they never depend on the host's real settings.
	// http.ProxyFromEnvironment caches the environment for the life of the
	// process, so tests swap the whole function rather than the variables.
	readSystemProxy      = readSystemProxyFromSCUtil
	proxyFromEnvironment = http.ProxyFromEnvironment
)

// proxyForRequest resolves the proxy for an outbound provider request. The
// environment wins when it says anything, so a terminal launch and CI keep
// their usual overrides, and the macOS system configuration is the fallback.
func proxyForRequest(request *http.Request) (*url.URL, error) {
	fromEnv, err := proxyFromEnvironment(request)
	if err != nil || fromEnv != nil {
		return fromEnv, err
	}
	if request == nil || request.URL == nil {
		return nil, nil
	}
	return cachedSystemProxy().proxyFor(request.URL.Hostname()), nil
}

// cachedSystemProxy re-reads the settings periodically rather than once, so
// turning a proxy on or off takes effect without restarting the app.
func cachedSystemProxy() systemProxy {
	systemProxyMu.Lock()
	defer systemProxyMu.Unlock()
	if time.Now().Before(systemProxyExpires) {
		return systemProxyCache
	}
	systemProxyCache = parseSystemProxy(readSystemProxy())
	systemProxyExpires = time.Now().Add(systemProxyTTL)
	return systemProxyCache
}

func (p systemProxy) proxyFor(host string) *url.URL {
	if p.httpsProxy == nil {
		return nil
	}
	host = canonicalHost(host)
	if host == "" {
		return nil
	}
	for _, pattern := range p.exceptions {
		if matchesProxyException(host, pattern) {
			return nil
		}
	}
	return p.httpsProxy
}

// matchesProxyException implements the subset of macOS bypass syntax that can
// apply to a provider host: an exact name, or a "*.example.com" suffix. CIDR
// entries such as the default "169.254/16" only ever match literal addresses,
// which no provider host is.
func matchesProxyException(host, pattern string) bool {
	pattern = canonicalHost(pattern)
	switch {
	case pattern == "":
		return false
	case pattern == "*":
		return true
	case strings.HasPrefix(pattern, "*."):
		suffix := pattern[1:]
		return host == pattern[2:] || strings.HasSuffix(host, suffix)
	default:
		return host == pattern
	}
}

func readSystemProxyFromSCUtil() string {
	ctx, cancel := context.WithTimeout(context.Background(), systemProxyTimeout)
	defer cancel()
	// Absolute path: this must not resolve through a caller-controlled PATH.
	output, err := exec.CommandContext(ctx, scutilPath, "--proxy").Output()
	if err != nil {
		return ""
	}
	return string(output)
}

// parseSystemProxy reads the flat "Key : Value" dictionary that scutil prints.
// Only the HTTPS entries matter because the allowlist transport refuses any
// scheme other than HTTPS. A PAC configuration is deliberately not honoured:
// evaluating it needs a JavaScript engine, and guessing would route provider
// tokens somewhere the user did not ask for.
func parseSystemProxy(raw string) systemProxy {
	var (
		result     systemProxy
		enabled    bool
		host       string
		port       string
		inArray    bool
		arrayField string
	)
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if inArray {
			if trimmed == "}" {
				inArray = false
				continue
			}
			if _, value, ok := splitDictionaryLine(trimmed); ok && arrayField == "ExceptionsList" {
				result.exceptions = append(result.exceptions, value)
			}
			continue
		}
		key, value, ok := splitDictionaryLine(trimmed)
		if !ok {
			continue
		}
		if strings.HasPrefix(value, "<array>") {
			inArray = true
			arrayField = key
			continue
		}
		switch key {
		case "HTTPSEnable":
			enabled = value == "1"
		case "HTTPSProxy":
			host = value
		case "HTTPSPort":
			port = value
		}
	}
	if !enabled || host == "" {
		return result
	}
	if port == "" {
		port = "443"
	}
	result.httpsProxy = &url.URL{Scheme: "http", Host: net.JoinHostPort(host, port)}
	return result
}

func splitDictionaryLine(line string) (key, value string, ok bool) {
	index := strings.Index(line, " : ")
	if index < 0 {
		return "", "", false
	}
	return strings.TrimSpace(line[:index]), strings.TrimSpace(line[index+3:]), true
}
