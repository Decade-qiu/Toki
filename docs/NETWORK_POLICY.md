# Network & Security Policy

## Core Principles

Toki is strictly **local-first** and **zero-telemetry**. It only makes outbound network requests to fetch subscription plan quotas (and Cursor's official Usage CSV) directly from the corresponding AI provider APIs. Usage history, prompts, assistant replies, tool payloads, and cross-agent analytics never leave your Mac.

Every public provider HTTP client is enforced by `internal/security.AllowlistTransport`:

- **HTTPS only**: Non-HTTPS schemes are rejected.
- **Explicit host allowlist**: Each provider client may only connect to its explicitly declared hostnames.
- **Redirect re-validation**: HTTP redirects are re-checked against the same host allowlist before following.
- **Default deny**: Any unknown host is rejected.

## Outbound Proxy Support

For quota checks, outbound requests resolve proxy settings in the following order:

1. Standard environment variables (e.g., `HTTPS_PROXY`).
2. macOS System Proxy settings (polled every 30 seconds so proxy changes take effect without restarting).
3. Direct connection when neither is configured.

Reading macOS System Proxy settings ensures GUI launches from Finder or Login Items work seamlessly even without shell environment variables. Using a local HTTPS proxy does not expand credential exposure: for HTTPS targets, the proxy only sees `CONNECT host:port`, TLS terminates end-to-end with standard certificate verification, and authorization headers and response bodies remain encrypted. Host allowlist checks always evaluate the target request URL.

For security, PAC (Proxy Auto-Config) script evaluation is intentionally disabled; if a system only enables PAC with no fixed HTTPS proxy host, Toki connects directly.

## Outbound Destinations

| Provider | Allowed Host(s) | Purpose | Credentials Sent |
|---|---|---|---|
| **Codex** | `chatgpt.com` | Fetch subscription plan quota | Codex OAuth Token, Account ID |
| **Cursor** | `cursor.com`, `www.cursor.com` | Fetch subscription quota and official Usage CSV | Cursor Session Token |
| **Grok** | `cli-chat-proxy.grok.com` | Fetch monthly quota and plan tier | Grok Session Token |
| **Kimi Code** | `api.kimi.com` | Fetch plan quota | Kimi OAuth Access Token |
| **Kimi Code** | `auth.kimi.com` | Refresh expired OAuth token | Kimi OAuth Refresh Token |
| **AntiGravity** | `127.0.0.1` | Query local agent daemon quota | Local loopback CSRF Token only |

- **Claude Code** reads its local statusline snapshot on disk and makes **no** outbound network requests.
- **Local usage parsing** (other than Cursor's official Usage CSV) reads local files only. Cursor credentials are read exclusively from Toki's own `cursor-credentials.json` or Cursor's official local login state—never from third-party analytics tools.

## Optional Per-App AI Proxy Management

The optional **Proxy** manager (`proxy/Sources/DecadeGemini`) is completely decoupled from quota collection and analytics:

- **Minimal Local Probing**: While the Proxy tab is open or active, Toki performs a minimal SOCKS5 handshake probe against the configured local upstream gateway (default `127.0.0.1:7890`), exchanging only protocol version and auth method.
- **Scoped Per-App Forwarding**: When enabled, Toki passes an explicit rule profile over stdin to the signed local `ProxyBridge` CLI, forwarding only non-loopback TCP 443 connections for the configured target AI application(s) (currently shipping with a Gemini macOS app profile, with additional customizable AI app profiles planned). UDP, DNS proxying, loopback traffic, and unrelated processes are excluded.
- **No Global System Mutation**: Toki never modifies macOS system proxy settings, TUN mode toggles, system certificates, or target app login configurations.
- **Log & Diagnostics Isolation**: Proxy events are kept in a bounded in-memory buffer by default. ProxyBridge and your upstream proxy (e.g., Clash) manage their own network permissions, routing rules, and logs independently. Do not run multiple controllers against the same ProxyBridge network extension simultaneously.

## Credential & Data Protection

- **File Permissions**: The data directory (`~/Library/Application Support/Decade/`) uses `0700` permissions; sensitive state and cache files use `0600`.
- **Credential Isolation**: Provider access tokens remain in memory during collection and are never logged, exposed to the SwiftUI layer, or written to `quota-cache.json` or `snapshot-cache.json`.
- **No Content Persistence**: Only normalized token counts, timestamps, model/project/tool metadata, and sanitized error summaries are persisted to disk.

## Explicitly Prohibited

- Any telemetry, analytics reporting, or remote crash-reporting endpoints.
- Attaching prompts, replies, local repository contents, or cross-agent usage totals to any provider request.
- Adding a new provider without updating this policy document and the corresponding `AllowlistTransport` unit tests.
