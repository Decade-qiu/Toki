# Supported Sources & Counting Rules

## Local Usage Log Sources

All local usage parsers are compiled directly into `internal/agents` and run inside the bundled `TokiCollector` helper. No external daemon or third-party analytics tool is required.

| Source | Collection Method | Session Tracking | Status |
|---|---|---|---|
| **Claude Code / Claude App / Cowork / oh-my-claudecode** | Local session logs and JSONL records | Supported | Supported |
| **Codex / Codex CLI** | Local rollout / session logs (including `.jsonl.zst` archives), split into `codex` and `codex-cli` via `session_meta` `originator` / `source` | Supported | Supported |
| **Cursor** | Workspace state and Hooks logs | Supported when Workspace / Hook data is available | Supported |
| **AntiGravity (Hub / IDE)** | Local `conversations/*.db` | Counted per conversation DB with branched messages deduplicated | Supported |
| **AntiGravity CLI** | Local `conversations/*.db` with duplicate requests removed across forks | Counted per conversation DB with branched messages deduplicated | Supported |
| **Gemini CLI** | Local session logs | Supported | Supported |
| **Grok Build** | Local agent-host `session.sqlite` stores and daemon usage logs | Supported | Supported |
| **Kimi Code** | Local session logs | Supported | Supported |
| **OpenCode** | Local SQLite database and JSON session records | Supported | Supported |
| **Amp** | Local session logs | Supported | Supported |
| **GitHub Copilot** | Local CLI session logs (`session-state/*/events.jsonl`), OTel logs, and VS Code Chat debug logs | Supported | Supported |
| **OpenClaw** | Local session logs | Supported | Supported |
| **Hermes Agent** | Local SQLite session database | Supported | Supported |
| **Droid** | Local session config and usage logs | Supported | Supported |
| **Pi / oh-my-pi** | Local JSONL session logs | Supported | Supported |
| **Zed** | Local thread / session records | Supported | Supported |
| **DeepSeek Harness (`dsh`)** | Local session logs (`.jsonl` / `.jsonl.zstd`) and projection cache fallback | Supported | Supported |

## Plan Quota Providers

Toki monitors live or cached subscription tier, usage/remaining percentage, and reset windows for the following providers:

- **Claude Code**: Queries `api.anthropic.com/api/oauth/usage` using local OAuth credentials (`$CLAUDE_CONFIG_DIR/.credentials.json`, `~/.claude/.credentials.json`, or manual Settings token; no macOS Keychain lookup), falling back to the local statusline snapshot.
- **Codex**: Queried from `chatgpt.com` using local OAuth credentials.
- **Cursor**: Queried from `cursor.com` / `www.cursor.com` using manual Settings credentials (token or cookie), `cursor-credentials.json`, plaintext Cursor Desktop `state.vscdb` (read-only, normalized to `userId::jwt`; encrypted Cursor 3.x blobs are skipped without Keychain access), or `~/.config/cursor/auth.json`.
- **Grok**: Queried from `cli-chat-proxy.grok.com` using manual Settings credentials or `~/.grok/auth.json`.
- **AntiGravity**: Queried over local loopback (`127.0.0.1`) using the local daemon's CSRF token.
- **Kimi Code**: Queried from `api.kimi.com` (with token refresh via `auth.kimi.com`).
- **GitHub Copilot**: Queried from `api.github.com/copilot_internal/user` using manual Settings token, env vars, `~/.config/github-copilot/{apps,hosts}.json`, `~/.copilot/config.json`, or `gh auth token`.
- **Windsurf** (beta): Queried over local loopback (`127.0.0.1`) via `LanguageServerService/GetUserStatus` using auto-discovered or manually entered loopback URL, CSRF token, and optional Windsurf `state.vscdb` API key.
- **Zed** (beta): Queried from `cloud.zed.dev` (`/frontend/billing/usage` with session cookie and `/client/users/me` with client token or cookie; no macOS Keychain lookup).
- **OpenRouter**: Queried from `openrouter.ai` (`/api/v1/credits` for management keys, falling back to `/api/v1/key` for standard keys).
- **Z.ai**: Queried from `api.z.ai` or `open.bigmodel.cn` (`/api/monitor/usage/quota/limit`), supporting optional CN team `organization` and `project` headers.
- **Trae** (beta): Queried from `api.trae.cn`, `api-sg-central.trae.ai`, `api-us-east.trae.ai`, or `console.enterprise.trae.cn` using manual token or Trae Desktop `storage.json`.
- **WorkBuddy** (beta): Queried from `www.codebuddy.cn`, `copilot.tencent.com`, `www.workbuddy.cn`, or `www.codebuddy.ai` using manual token/cookie, env vars, or local WorkBuddy / CodeBuddy `.info` files.

## Counting & Aggregation Semantics

- **Cumulative Local History**: Normalized events are merged into monthly JSON shards (`usage/YYYY-MM.json`) by deterministic `event_id` using per-column maximums. Previously collected history is preserved even after upstream logs rotate out.
- **Dynamic Cost Calculation**: Estimated cost is computed dynamically from normalized token columns (uncached input, output, cache read, cache creation, reasoning) against the built-in pricing catalog (`internal/pricing`) on read, so pricing updates immediately apply to historical views. Optional overrides can be supplied via `pricing-overrides.json` in the data directory or `DECADE_PRICING_OVERRIDES`.
- **Zed Timestamp Anchoring**: Because Zed threads do not store per-message timestamps, first-observed timestamps for each `request_token_usage` entry are anchored in `collector/zed-usage.db` so resuming an older thread never shifts prior requests into a new bucket.
- **AntiGravity Hub Deduplication**: Reads user prompts and model replies from the local SQLite `steps` table, counting each independent conversation database once. Original session messages take precedence so branched/forked copies are never double-counted, and individual tool steps are not miscounted as separate sessions.
- **MCP Tool Calls**: Aggregated by MCP server name across full tool names, split `namespace`/`name` forms, and completed programmatic `exec` invocations. Tool capability listings and output echoes are excluded.
- **Skill Tokens**: Associates same-turn Codex token usage with Skills that were actually read or referenced (via static parsing of `SKILL.md` reads, shell reads, or skill mentions—no commands in logs are ever executed). When multiple skills participate in the same turn, tokens are attributed to each participating skill and should not be summed across skills to derive total spend.
- **365-Day Activity Heatmap**: Always generates the trailing 365 calendar days, leaving inactive days blank so column alignment, month labels, and active-day counts stay consistent.
