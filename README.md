<div align="center">

<img src="packaging/Toki.png" width="128" height="128" alt="Toki Logo" />

# Toki

**A local-first native macOS menu bar app for AI coding agent usage analytics, plan quota monitoring, and optional per-app AI proxy management.**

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
    <td align="center"><img src="docs/assets/overview-dark.png" width="260" alt="Overview (Dark)" /><br /><sub><b>Overview</b> (Dark)</sub></td>
    <td align="center"><img src="docs/assets/insights-light.png" width="260" alt="Insights (Light)" /><br /><sub><b>Insights</b> (Light)</sub></td>
    <td align="center"><img src="docs/assets/settings-light.png" width="260" alt="Settings (Light)" /><br /><sub><b>Settings</b> (Light)</sub></td>
  </tr>
</table>
</div>

---

## What is Toki?

Toki lives in your macOS menu bar and gives you a unified, private dashboard for all your AI coding tools. It parses local agent logs into cumulative usage history, monitors live subscription plan quotas across providers, and offers an optional per-app proxy controller for routing AI desktop tools cleanly through your local proxy gateway.

## Why Toki

- **Local-First & Zero Telemetry**: All usage history, monthly JSON shards, and caches stay strictly on your Mac—no account, no cloud backend, and zero analytics telemetry. Prompts, replies, and tool payloads are never uploaded or persisted. Outbound traffic is restricted to an explicit HTTPS host allowlist for quota checks.
- **Lightweight & Native macOS**: Built directly with SwiftUI and AppKit (`NSStatusItem` + `NSPanel`)—no Electron, no WebView, and no resident HTTP server. The bundled Go collector runs on demand, updates the local snapshot atomically, and exits immediately.
- **Polished UI & Complete Analytics**: Thoughtful native design with **System / Light / Dark** appearance, **8 visual themes**, **11 languages**, and both anchored popover and floating window modes. Tracks tokens (input, output, cache read/write, reasoning), estimated cost, 365-day activity heatmaps, and breakdowns by model, agent, project, skill, MCP server, and messages—with one-click full PNG export (`⇧⌘C`).

## Supported AI Tools

| Category | Supported Tools / Providers |
|---|---|
| **Local Usage Logs** | Claude Code, Claude App / Cowork, oh-my-claudecode, Codex, Cursor, AntiGravity (Hub / IDE / CLI), Gemini CLI, Grok Build, Kimi Code, OpenCode, Amp, GitHub Copilot, OpenClaw, Hermes Agent, Droid, Pi / oh-my-pi, Zed |
| **Plan Quotas** | Claude Code (local statusline), Codex, Cursor, Grok, AntiGravity (local loopback), Kimi Code |

See [docs/SOURCE_SUPPORT.md](docs/SOURCE_SUPPORT.md) for collection methods and counting semantics.

## Proxy Management (Optional)

Toki includes an optional **Proxy** manager (`⌘3`) for routing AI desktop tools through a local upstream gateway (such as a local SOCKS5 proxy) on a per-app basis—without enabling system-wide TUN mode or modifying global system proxy settings.

- **Per-App Forwarding**: Applies scoped forwarding rules via [ProxyBridge](https://github.com/InterceptSuite/ProxyBridge) so only selected AI apps route through your local gateway, while leaving other apps and loopback traffic untouched.
- **Built-In Diagnostics & Controls**: Provides a master switch, live forwarding status, upstream SOCKS5 handshake checks, signature/environment verification, optional auto-toggle when launching the target app, and an in-memory event log.
- **Extensible Profiles**: Currently ships with a ready-to-use macOS AI desktop profile (Gemini app TCP 443 forwarding), with additional customizable AI tool profiles planned.

> [!NOTE]
> Proxy components are completely optional. If you only use Toki for usage analytics and quota tracking, no proxy setup is required.

## Build & Run

### Requirements

- **macOS 13** or later
- **Xcode 16+** (Swift 6 toolchain)
- **Go 1.26.3+** (bundled into `Toki.app` at build time; end users do not need Go)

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
- [Network & Security Policy](docs/NETWORK_POLICY.md)
- [Architecture Overview](docs/ARCHITECTURE.md)

## License

Licensed under the [Apache License 2.0](LICENSE). Third-party notices are listed in [NOTICE](NOTICE).
