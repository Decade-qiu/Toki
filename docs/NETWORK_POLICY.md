# Network & Security Policy

## Core Principles

Toki is strictly **local-first** and **zero-telemetry**. The collector contacts provider APIs for subscription quotas and Cursor's official Usage CSV. The optional Proxy manager also contacts user-configured proxy servers as described below. Toki does not upload collected usage history, prompts, assistant replies, tool payloads or cross-agent analytics.

Every public provider HTTP client is enforced by `internal/security.AllowlistTransport`:

- **HTTPS only**: Non-HTTPS schemes are rejected.
- **Explicit host allowlist**: Each provider client may only connect to its explicitly declared hostnames.
- **Redirect re-validation**: HTTP redirects are re-checked against the same host allowlist before following.
- **Default deny**: Any unknown host is rejected.

## Outbound Proxy Support

The collector resolves outbound proxy settings for quota checks in the following order. Endpoints in the [per-app Proxy manager](PROXY.md) have a separate configuration.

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

## Optional Per-App Proxy Management

The [Proxy manager](PROXY.md) sends probes to servers chosen by the user. ProxyBridge forwards matching app traffic to those servers. The collector’s provider allowlist applies only to the collector’s requests.

- **Probing**. Manual tests contact the chosen SOCKS5 or HTTP endpoints. Startup tests each endpoint referenced by an enabled rule on an enabled app. Periodic checks and wake checks cover only endpoints in the active session. A SOCKS5 negotiation or HTTP `OPTIONS *` response measures server responsiveness. It does not verify a tunnel to an outside site.
- **Authentication**. Usernames and Keychain references are stored in `proxy.json`. Passwords are stored in macOS Keychain and included in the in-memory profile sent over stdin to the signed CLI. SOCKS5 password negotiation and HTTP Basic authentication do not encrypt credentials on the wire. Use trusted endpoints and networks.
- **Scope**. Profiles explicitly identify selected application bundle IDs, destination IPs and TCP ports. UDP, DNS proxying, sending hostnames and loopback forwarding are disabled. Users can explicitly select embedded helper executables. Matching uses the full path inside the bundle. No helper wildcard is added. Connections may go directly when the CLI stops or restarts. Toki provides no network kill switch.
- **System settings**. Users may import a copy of fixed macOS proxy settings. Toki does not run PAC scripts, read third-party VPN preferences or change global proxy settings, certificates or target app login data. ProxyBridge manages its own network extension and permissions.
- **Activity and diagnostics**. Toki checks each forwarded connection against the active rules. The latest 80 events share one in-memory list. Connection entries include the process label, reported destination IP or hostname, port, proxy type and matched endpoint name when available. Toki does not save this list or raw CLI logs to disk or perform DNS lookups for the list. Destination IPs entered in routing rules remain part of the saved configuration. **Copy destination** puts the selected host and port on the system clipboard. **Copy diagnostics** omits addresses, credentials, names, identifiers and raw event text.
- **Opt-in console output.** With the explicit `--start --proxy-check` options, Toki also writes the initial activation and up to five connection summaries to standard output during the first three minutes or until the session ends. These contain endpoint protocols, probe results and aggregate and ordered per-app counts. A redirected output file remains under the caller’s control.

## Credential & Data Protection

- **File Permissions**: The data directory (`~/Library/Application Support/Decade/`) uses `0700` permissions; sensitive state and cache files use `0600`.
- **Credential Isolation**: Provider access tokens remain in memory during collection and are never logged, exposed to the SwiftUI layer, or written to `quota-cache.json` or `snapshot-cache.json`.
- **Usage data**. Only normalized token counts, timestamps, model/project/tool metadata, and sanitized error summaries are persisted to disk.

## Explicitly Prohibited

- Any telemetry, analytics reporting, or remote crash-reporting endpoints.
- Attaching prompts, replies, local repository contents, or cross-agent usage totals to any provider request.
- Adding a new provider without updating this policy document and the corresponding `AllowlistTransport` unit tests.
