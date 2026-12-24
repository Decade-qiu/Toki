# Live ProxyBridge check

For normal setup and app-level checks, see the [Proxy guide](../../../docs/PROXY.md).

This opt-in macOS test uses the signed ProxyBridge CLI and its network extension. It links the same TokiProxy model, profile generator, probe, process controller and event parser used by the app. It does not send user application traffic or use the production configuration store.

## Prerequisites

Use a Mac with the ProxyBridge extension already approved. No other controller may own the extension during the live run. The runner refuses to take over a busy controller. Never force another instance to exit from a test. Run the commands from the repository root with Xcode and Python 3 available. Substitute the active network interface for en0 when needed. The address must be a private IPv4 address assigned to this Mac.

```sh
make native-test
bash Packages/TokiProxy/IntegrationTests/prepare.sh
cd bin/live-proxy
python3 ../../Packages/TokiProxy/IntegrationTests/fixtures.py "$(ipconfig getifaddr en0)" --preflight
python3 ../../Packages/TokiProxy/IntegrationTests/fixtures.py "$(ipconfig getifaddr en0)"
```

Preflight checks a direct connection and both endpoints without starting a tunnel. The second command temporarily applies the test rules through ProxyBridge. Its normal exit and error handlers stop the test session. Check the CLI and extension state separately if the runner is forcibly interrupted.

## Isolation and evidence

The fixture creates ad hoc signed test bundles and a separately signed helper in the first bundle. It binds two local gateways to random loopback ports. Both accept only a single fixed destination on the Mac. The test origin uses an ephemeral port and accepts a random one-use-per-run challenge only from the Mac. A gateway labels a response only after forwarding the challenge and reading a correct response from the origin. The runner checks both the returned data and Toki's app-level counters. No external website or third-party credential is needed.

Observed with ProxyBridge 4.3.0 and extension build 12 on macOS:

| Test | Observed |
| --- | --- |
| Before activation | A direct |
| Two enabled apps | A via SOCKS5, B via HTTP CONNECT |
| Selected embedded helper | Via A's SOCKS5 endpoint |
| Unselected bundle, unmatched TCP port, loopback | Direct |
| App counters | A 2, B 1 |
| Save A's new endpoint and disable B | Confirmed cleanup and reload, A via HTTP CONNECT, B direct |
| Stop and repeat A | Rules cleared, A direct |

ProxyBridge can acknowledge a stopped tunnel before macOS finishes updating its network paths. During reload, Toki retries an unavailable endpoint once after 650 ms. The test checks TCP routing and local data integrity. Verify a real app’s process selection and upstream response separately.
