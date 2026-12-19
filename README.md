<div align="center">

<img src="packaging/Toki.png" width="128" height="128" alt="Toki Logo" />

# Toki

**A local-first native macOS menu bar app for AI coding agent usage analytics, plan quota monitoring, and optional per-app proxy management.**

[![Platform](https://img.shields.io/badge/platform-macOS%2013%2B-000000?logo=apple&logoColor=white)](https://www.apple.com/macos/)
[![Swift](https://img.shields.io/badge/Swift-6.0%2B-F05138?logo=swift&logoColor=white)](https://www.swift.org/)
[![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

[Why Toki](#why-toki) · [Supported AI Tools](#supported-ai-tools) · [Proxy Management](#proxy-management-optional) · [Build & Run](#build--run) · [Documentation](#documentation) · [License](#license)

</div>

<br />

<div align="center">
<table>
  <tr>
    <td align="center"><img src="docs/assets/overview-dark.png" width="200" alt="Overview (Dark)" /><br /><sub><b>Overview</b> (Dark)</sub></td>
    <td align="center"><img src="docs/assets/insights-light.png" width="200" alt="Insights (Light)" /><br /><sub><b>Insights</b> (Light)</sub></td>
    <td align="center"><img src="docs/assets/proxy-light.png" width="200" alt="Proxy (Light)" /><br /><sub><b>Proxy</b> (Light)</sub></td>
    <td align="center"><img src="docs/assets/settings-light.png" width="200" alt="Settings (Light)" /><br /><sub><b>Settings</b> (Light)</sub></td>
  </tr>
</table>
</div>

---

## What is Toki?

Toki brings usage history, estimated costs and live plan quotas for your AI coding tools into one macOS menu bar panel.

## Why Toki

- **Local-first, zero telemetry.** Usage history stays on your Mac. Toki requires no account of its own. Quota checks use approved hosts.
- **Native macOS.** SwiftUI and AppKit power the interface. The Go collector runs on demand and exits after updating your data.
- **Ultra-lightweight.** No WebView, no local HTTP server and no resident daemon. Idle CPU stays near `0%` with a small memory footprint and instant snapshot-backed loading. The collector uses incremental source caching, skips rewriting unchanged monthly shards and exits after each refresh, while the panel evicts hidden views under memory pressure.
- **Detailed analytics.** Explore token counts, costs and 365 days of activity by tool, model or project. Export a full page with `⇧⌘C`. Choose from 8 themes, 11 languages and popover or floating window modes.
- **Optional per-app proxy.** Route selected apps and helpers through SOCKS5 or HTTP endpoints, set TCP rules and check connection counts without changing the system proxy.

## Supported AI Tools

| Category | Supported Tools / Providers |
|---|---|
| **Local Usage Logs** | Claude Code, Claude App / Cowork, oh-my-claudecode, Codex, Cursor, AntiGravity (Hub / IDE / CLI), Gemini CLI, Grok Build, Kimi Code, OpenCode, Amp, GitHub Copilot, OpenClaw, Hermes Agent, Droid, Pi / oh-my-pi, Zed, DeepSeek Harness (`dsh`) |
| **Plan Quotas** | Claude Code (OAuth or local statusline), Codex, Cursor, Grok, AntiGravity (local loopback), Kimi Code, GitHub Copilot, Windsurf (beta), Zed (beta), OpenRouter, Z.ai, Trae (beta), WorkBuddy (beta) |

See [docs/SOURCE_SUPPORT.md](docs/SOURCE_SUPPORT.md) for collection methods and counting semantics.

## Proxy Management (Optional)

Open **Proxy** (`⌘3`) to add an endpoint and choose an app. Forwarding requires [ProxyBridge for macOS](https://github.com/InterceptSuite/ProxyBridge). Usage tracking and quotas work independently. See the [Proxy guide](docs/PROXY.md) for setup and examples.

## Build & Run

### Requirements

- **macOS 13** or later
- **Xcode 16+** (Swift 6 toolchain)
- **Go 1.26.3+** to build the bundled collector. End users do not need Go.

### Commands

```bash
make app          # Build and verify dist/Toki.app
make run          # Build (if needed) and launch dist/Toki.app
make test         # Run Swift package tests and Go unit tests
make smoke        # Run native UI smoke checks with synthetic sample data
make release      # Build universal Release archive + checksum ZIP
make scan         # Run an incremental collection and print JSON
```

- **Sample Mode**: Run with `TOKI_SAMPLE=1` to explore the UI with synthetic data and isolated temporary settings.
- **Custom Data Dir**: Local data defaults to `~/Library/Application Support/Decade/` and can be overridden with `DECADE_DATA_DIR`.
- **Signing & Notarization**: Local builds default to ad hoc signing (`SIGN_IDENTITY=-`). For distribution, pass `SIGN_IDENTITY` and `NOTARY_PROFILE` to `make release`.

## Documentation

- [Supported Sources & Counting Rules](docs/SOURCE_SUPPORT.md)
- [Per-App Proxy Guide](docs/PROXY.md)
- [Network & Security Policy](docs/NETWORK_POLICY.md)
- [Architecture Overview](docs/ARCHITECTURE.md)

## License

Licensed under the [Apache License 2.0](LICENSE). Third-party notices are listed in [NOTICE](NOTICE).
