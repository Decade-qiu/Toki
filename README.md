<div align="center">

<img src="packaging/Toki.png" width="128" height="128" alt="Toki Logo" />

# Toki

**Know what you used. Know what’s left. Know why.**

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
    <td align="center"><img src="docs/assets/overview-dark.png" width="210" alt="Overview (Dark)" /><br /><sub><b>Overview</b> (Dark)</sub></td>
    <td align="center"><img src="docs/assets/activity-dark.png" width="210" alt="Activity (Dark)" /><br /><sub><b>Activity</b> (Dark)</sub></td>
    <td align="center"><img src="docs/assets/insights-light.png" width="210" alt="Insights (Light)" /><br /><sub><b>Insights</b> (Light)</sub></td>
    <td align="center"><img src="docs/assets/proxy-light.png" width="210" alt="Proxy (Light)" /><br /><sub><b>Proxy</b> (Light)</sub></td>
  </tr>
</table>
</div>

---

## What is Toki?

Toki is a local-first, native macOS menu bar app for tracking AI coding agent usage. Review token usage and estimated costs over time by tool and model, check live plan quotas, and see when they reset. You can also manage proxy settings for individual apps.

Use **Overview** (`⌘1`) for totals, live quotas, interactive usage trends, and active proxied apps; **Activity** (`⌘2`) for the daily activity heatmap and coding rhythm; **Insights** (`⌘3`) for tools, models, cache, skills, and MCP; and **Proxy** (`⌘4`) for per-app routing. Open **Settings** with `⌘,`. Pin the panel to keep it above ordinary windows across desktops, or unpin it to return to the menu bar. The three usage views share a date range. Hover a heatmap cell to preview its date and token total below the grid, click to expand daily details, and choose **Daily insights** to inspect that day (press Escape to return to Activity).

## Why Toki

- **Unified analytics & live quotas.** Break down token usage, estimated costs, and 365 days of activity by tool, model, or project—alongside real-time plan quotas across 18+ AI coding tools.
- **Local-first, zero telemetry.** Usage history stays on your Mac with no Toki account required. Outbound requests are strictly limited to approved hosts for quota checks.
- **Native macOS, ultra-lightweight.** Built with SwiftUI, AppKit, and an on-demand Go collector—no WebView, no local HTTP server, and no resident daemon. Idle CPU stays near `0%` with a small memory footprint and instant snapshot-backed loading.
- **Optional per-app proxy.** Route selected apps and helper processes through SOCKS5 or HTTP endpoints without changing your system-wide proxy.


## Supported AI Tools

| Category | Supported Tools / Providers |
|---|---|
| **Local Usage Logs** | Claude Code, Claude App / Cowork, oh-my-claudecode, Codex, Cursor, AntiGravity (Hub / IDE / CLI), Gemini CLI, Grok Build, Kimi Code, OpenCode, Amp, GitHub Copilot, OpenClaw, Hermes Agent, Droid, Pi / oh-my-pi, Zed, DeepSeek Harness |
| **Plan Quotas** | Claude Code (OAuth or local statusline), Codex, Cursor, Grok, AntiGravity (local loopback), Kimi Code, GitHub Copilot, Windsurf (beta), Zed (beta), OpenRouter, Z.ai, Trae (beta), WorkBuddy (beta) |

See [docs/SOURCE_SUPPORT.md](docs/SOURCE_SUPPORT.md) for collection methods and counting semantics.

## Proxy Management (Optional)

Open **Proxy** (`⌘4`) to add an endpoint (or import nodes directly from a local Clash / Mihomo client) and choose an app. Forwarding requires [ProxyBridge for macOS](https://github.com/InterceptSuite/ProxyBridge). Usage tracking and quotas work independently. See the [Proxy guide](docs/PROXY.md) for setup and examples.

## Build & Run

### Requirements

- **macOS 13** or later
- **Xcode 16+** (Swift 6 toolchain)
- **Go 1.26.3+** to build the bundled collector. End users do not need Go.

### Commands

```bash
make app          # Build and verify dist/Toki.app
make dmg          # Build dist/Toki.app and package dist/Toki-<version>-universal.dmg
make run          # Build (if needed) and launch dist/Toki.app
make test         # Run Swift package tests and Go unit tests
make xcode-test   # Run Xcode App unit tests (TokiTests)
make smoke        # Run native UI smoke checks with synthetic sample data
make release      # Build universal Release ZIP + DMG installers and SHA-256 checksums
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
