<div align="center">

<img src="packaging/Toki.png" width="128" height="128" alt="Toki Logo" />

# Toki

**A local-first macOS menu bar app for AI coding agent usage analytics, plan quota monitoring, and optional Gemini proxy management.**

[![Platform](https://img.shields.io/badge/platform-macOS%2013%2B-000000?logo=apple&logoColor=white)](https://www.apple.com/macos/)
[![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Swift](https://img.shields.io/badge/Swift-5.9%2B-F05138?logo=swift&logoColor=white)](https://www.swift.org/)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

[Features](#features) · [Supported Agents](#supported-agents--quotas) · [Proxy Management](#proxy-management-optional-gemini-proxy) · [Build & Run](#build--run) · [Privacy & Security](#privacy--security) · [Documentation](#documentation)

</div>

---

## Why Toki

- **100% Local-First**: Usage history, aggregations, and analytics snapshots live strictly on your Mac—no account, no server database, no cloud dashboard.
- **Zero Telemetry**: Prompts, assistant replies, tool arguments, and cross-agent analytics never leave your machine.
- **Allowlisted Quota Checks**: Outbound HTTPS requests are restricted to explicit provider hosts for fetching plan quotas (and Cursor's official usage CSV).
- **Loopback-Only UI Bridge**: The native menu bar WebView communicates with the local Go server exclusively over `127.0.0.1` protected by a per-process session cookie.

## Features

### Local Usage Analytics & Insights

- **Broad Local Log Parsing**: Built-in parsers (`internal/agents`) collect normalized token usage, sessions, skills, and MCP calls across major AI coding agents with no external daemon.
- **Overview & Insights Views**: Switch between **Overview** and **Insights** (plus an optional **Classic** layout) across **Today**, **7 Days**, **30 Days**, and **All Time**. Full-panel screenshot export captures both views seamlessly.
- **Granular Metrics**: Tracks total tokens, uncached input, regular output, cache read/creation, separately reported reasoning tokens, estimated cost, a 365-day activity heatmap, and breakdowns by model, project, agent, skill, MCP server, and user messages.
- **Cumulative Storage with Fast Incremental Scans**: Persists monthly JSON shards (`0700` directory, `0600` files, atomic `fsync` replacement) paired with a local SQLite scan cache. Repeated scans merge by deterministic event ID using per-column maximums, preserving history even after rolling upstream windows expire.

### Plan Quota Monitoring

- Fetches live subscription tier, usage percentage, remaining quota, and reset windows for **Claude Code** (via local statusline snapshot), **Codex**, **Cursor**, **Grok**, **AntiGravity** (local loopback only), and **Kimi Code**.
- Displays two primary meters per provider by default (weekly first, then 5-hour window) with one-click expansion, custom provider ordering/visibility, and configurable menu bar title metrics.
- Uses stale-while-revalidate caching so the popover opens instantly and stays resilient when offline or when a single provider fails.

### Native macOS Menu Bar Experience

- Built with native AppKit `NSStatusItem` and `NSPanel + WKWebView`, supporting both anchored popover and persistent desktop floating modes, global keyboard shortcuts, auto-refresh, and one-click full screenshot copy.
- Supports **System / Light / Dark** appearance and **8 built-in visual themes** (Default, Cobalt, Warm Paper, Twilight, Sakura, Forest Mist, Nordic Frost, Minimal Slate) with live swatch previews synced across both the main UI and the SwiftUI Proxy Manager.
- Master app icon lives at `packaging/Toki.png`; regenerate the `.icns` bundle and web icon anytime with `bash scripts/build_icon.sh`. The menu bar uses the monochrome template `ui/assets/toki-template.png`.

## Supported Agents & Quotas

| Category | Supported Tools / Providers |
|---|---|
| **Local Usage Logs** | Claude Code, Claude App / Cowork, oh-my-claudecode, Codex, Cursor, AntiGravity (Hub / IDE / CLI), Gemini CLI, Grok Build, Kimi Code, OpenCode, Amp, GitHub Copilot, OpenClaw, Hermes Agent, Droid, Pi / oh-my-pi, Zed |
| **Plan Quotas** | Claude Code (local statusline), Codex, Cursor, Grok, AntiGravity (local loopback), Kimi Code |

See [docs/SOURCE_SUPPORT.md](docs/SOURCE_SUPPORT.md) for detailed parsing and counting semantics.

## Proxy Management (Optional Gemini Proxy)

Toki includes a dedicated multi-tab SwiftUI **Proxy Manager** accessible from the top toolbar (**Proxy**), the Settings drawer (**Proxy Management**), or the menu bar right-click menu (**Proxy Management…**). Closing the popover does not stop an active proxy.

- **Overview**: Master switch, one-click proxy start + Gemini launch, per-app TCP 443 rule status, live forwarding counters, Gemini authentication status, and local SOCKS5/TUN health summary.
- **Config**: Local upstream gateway inspection (with SOCKS5 handshake test), active rule profile (`GeminiProxy-Phase1`), **Auto-toggle with Gemini** automation, and live environment checks (ProxyBridge signature, Gemini signature, Clash TUN, and SOCKS5 handshake).
- **Logs**: Inspect and clear the in-memory buffer of the latest 40 proxy events.

> [!NOTE]
> Installing proxy components is completely optional if you only use Toki for usage analytics and plan quotas.

### Proxy Prerequisites

1. Keep **Clash Party** running with **TUN disabled** and its local mixed port set to `7890`.
2. Ensure `/Applications/Gemini.app` and `/Applications/ProxyBridge.app` (verified with ProxyBridge 4.3.0) are installed and approve the ProxyBridge network extension in System Settings. Avoid running the ProxyBridge GUI app or another CLI controlling the same extension simultaneously.
3. Click **Start Proxy & Open Gemini** in the **Overview** tab—Toki verifies app signatures, local SOCKS5 handshake, and TUN state before loading the single TCP 443 forwarding rule and launching Gemini.
4. Turning off the proxy switch or quitting Toki cleanly terminates its managed child process and removes the forwarding rule.

## Build & Run

### Requirements

- **macOS 13** or later
- **Go 1.26.3+**
- **Xcode** with **Swift 5.9+** toolchain (the Swift module in [proxy/](proxy) is statically linked into the main binary)

### Commands

```bash
make test    # Run Swift, Go, and frontend unit tests
make build   # Compile bin/decade with cgo enabled (SQLite + Cocoa)
make app     # Build and ad-hoc sign dist/Toki.app
make scan    # Run a CLI incremental scan and print JSON output
make run     # Launch the menu bar app directly
```

### Local Data Directory & CLI Options

By default, Toki stores local data in:

```text
~/Library/Application Support/Decade/
```

Set `DECADE_DATA_DIR` to point development or test runs to an isolated directory.

Useful CLI & diagnostic options:

- `./bin/decade serve` — Start only the local web server for UI/API debugging.
- `./bin/decade rebuild` — Discard stored monthly shards and rebuild from logs currently on disk.
- `./bin/decade --check` — Check ProxyBridge/Gemini signatures, TUN state, SOCKS5 handshake, and auth log readability.
- `./bin/decade --render /abs/path/to/empty-dir` — Render four mock proxy state previews.
- `./bin/decade --test-cycle` — Run a live load-and-unload rule cycle (quit other proxy managers first).
- `./bin/decade --start --background --diagnose` — Launch the menu bar app, enable the proxy, and emit sanitized diagnostics.

Native desktop integration checks (run inside a logged-in macOS desktop session):

```bash
bash scripts/check_menubar.sh  # Verify native NSStatusItem, template icon, click & restart
make test-native               # Verify menu bar and default/classic UI proxy integration
```

## Privacy & Security

- **Strict Host Allowlist**: Every public provider HTTP client uses `internal/security.AllowlistTransport` (HTTPS-only, fixed hosts, re-validated on redirects).
- **Proxy-Aware**: Honors standard environment proxies (`HTTPS_PROXY`) and macOS System Proxy settings (polled every 30 seconds).
- **Credential Isolation**: Access tokens remain in memory and are never logged, exposed to the UI API, or written to `quota-cache.json`.
- **No Content Persistence**: Only normalized counts and metadata are stored; prompts and responses are never written to disk.

## Documentation

- [Architecture & Development Guide](docs/DEVELOPMENT_PLAN.md)
- [Supported Sources & Counting Rules](docs/SOURCE_SUPPORT.md)
- [Local Data Format](docs/DATA_FORMAT.md)
- [Network & Security Policy](docs/NETWORK_POLICY.md)

## License

Licensed under the [Apache License 2.0](LICENSE). Third-party font and dependency notices are listed in [NOTICE](NOTICE).
