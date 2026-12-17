package security

import (
	"net/http"
	"net/url"
	"testing"
	"time"
)

// Real `scutil --proxy` output from a Mac with a system HTTPS proxy.
const scutilWithProxy = `<dictionary> {
  ExceptionsList : <array> {
    0 : *.local
    1 : 169.254/16
    2 : internal.example.com
  }
  FTPPassive : 1
  HTTPEnable : 1
  HTTPPort : 7890
  HTTPProxy : 127.0.0.1
  HTTPSEnable : 1
  HTTPSPort : 7890
  HTTPSProxy : 127.0.0.1
  ProxyAutoConfigEnable : 0
}`

// Real output from a Mac with no proxy configured.
const scutilWithoutProxy = `<dictionary> {
  ExceptionsList : <array> {
    0 : *.local
    1 : 169.254/16
  }
  FTPPassive : 1
}`

func TestParseSystemProxy(t *testing.T) {
	t.Run("reads the HTTPS proxy and its exceptions", func(t *testing.T) {
		got := parseSystemProxy(scutilWithProxy)
		if got.httpsProxy == nil {
			t.Fatal("expected a proxy")
		}
		if got.httpsProxy.String() != "http://127.0.0.1:7890" {
			t.Fatalf("got %q", got.httpsProxy.String())
		}
		if len(got.exceptions) != 3 {
			t.Fatalf("got exceptions %v", got.exceptions)
		}
	})

	t.Run("no proxy configured yields no proxy", func(t *testing.T) {
		if got := parseSystemProxy(scutilWithoutProxy); got.httpsProxy != nil {
			t.Fatalf("got %v", got.httpsProxy)
		}
	})

	t.Run("a disabled proxy is not used even when a host is present", func(t *testing.T) {
		raw := "<dictionary> {\n  HTTPSEnable : 0\n  HTTPSProxy : 127.0.0.1\n  HTTPSPort : 7890\n}"
		if got := parseSystemProxy(raw); got.httpsProxy != nil {
			t.Fatalf("got %v", got.httpsProxy)
		}
	})

	t.Run("unreadable settings yield no proxy", func(t *testing.T) {
		if got := parseSystemProxy(""); got.httpsProxy != nil {
			t.Fatalf("got %v", got.httpsProxy)
		}
	})
}

func TestSystemProxyExceptions(t *testing.T) {
	config := parseSystemProxy(scutilWithProxy)
	cases := []struct {
		host    string
		proxied bool
	}{
		{"chatgpt.com", true},
		{"cursor.com", true},
		{"internal.example.com", false},
		{"host.local", false},
		{"local", false},
	}
	for _, item := range cases {
		got := config.proxyFor(item.host) != nil
		if got != item.proxied {
			t.Errorf("%s: proxied=%v, want %v", item.host, got, item.proxied)
		}
	}
}

func TestProxyForRequestPrefersEnvironment(t *testing.T) {
	swapSystemProxy(t, scutilWithProxy)
	swapEnvironmentProxy(t, "http://127.0.0.1:9999")

	request, err := http.NewRequest(http.MethodGet, "https://chatgpt.com/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := proxyForRequest(request)
	if err != nil {
		t.Fatal(err)
	}
	if proxy == nil || proxy.Host != "127.0.0.1:9999" {
		t.Fatalf("got %v, want the environment proxy", proxy)
	}
}

func TestProxyForRequestFallsBackToSystemSettings(t *testing.T) {
	swapSystemProxy(t, scutilWithProxy)
	// A GUI launch inherits no shell environment, which is the case that made
	// provider requests time out.
	swapEnvironmentProxy(t, "")

	request, err := http.NewRequest(http.MethodGet, "https://chatgpt.com/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := proxyForRequest(request)
	if err != nil {
		t.Fatal(err)
	}
	if proxy == nil || proxy.Host != "127.0.0.1:7890" {
		t.Fatalf("got %v, want the system proxy", proxy)
	}
}

func TestProxyForRequestWithoutSystemProxy(t *testing.T) {
	swapSystemProxy(t, scutilWithoutProxy)
	swapEnvironmentProxy(t, "")

	request, err := http.NewRequest(http.MethodGet, "https://chatgpt.com/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := proxyForRequest(request)
	if err != nil {
		t.Fatal(err)
	}
	if proxy != nil {
		t.Fatalf("got %v, want a direct connection", proxy)
	}
}

// swapSystemProxy installs canned settings and clears the cache on both sides
// of the test so ordering cannot leak state between cases.
func swapSystemProxy(t *testing.T, raw string) {
	t.Helper()
	original := readSystemProxy
	readSystemProxy = func() string { return raw }
	resetSystemProxyCache()
	t.Cleanup(func() {
		readSystemProxy = original
		resetSystemProxyCache()
	})
}

// swapEnvironmentProxy stands in for the environment lookup. An empty value
// means the process saw no proxy variables at all, which is what a GUI launch
// looks like.
func swapEnvironmentProxy(t *testing.T, raw string) {
	t.Helper()
	original := proxyFromEnvironment
	proxyFromEnvironment = func(*http.Request) (*url.URL, error) {
		if raw == "" {
			return nil, nil
		}
		return url.Parse(raw)
	}
	t.Cleanup(func() { proxyFromEnvironment = original })
}

func resetSystemProxyCache() {
	systemProxyMu.Lock()
	defer systemProxyMu.Unlock()
	systemProxyCache = systemProxy{}
	systemProxyExpires = time.Time{}
}
