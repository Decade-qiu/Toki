# Supported Sources & Counting Rules

## Local Usage Log Sources

All local usage parsers are compiled directly into `internal/agents` and run inside the bundled `TokiCollector` helper. No external daemon or third-party analytics tool is required.

| Source | Collection Method | Session Tracking | Status |
|---|---|---|---|
| **Claude Code / Claude App / Cowork / oh-my-claudecode** | Local session logs and JSONL records | Supported | Supported |
| **Codex** | Local rollout / session logs (including `.jsonl.zst` archives) | Supported | Supported |
| **Cursor** | Official Usage CSV, Workspace state, and Hooks logs | Supported when Workspace / Hook data is available | Supported |
| **AntiGravity (Hub / IDE / CLI)** | Local `conversations/*.db` (deduplicated across sessions) and CLI logs | Counted per conversation DB with branched messages deduplicated | Supported |
| **Gemini CLI** | Local session logs | Supported | Supported |
| **Grok Build** | Local session and usage logs | Supported | Supported |
| **Kimi Code** | Local session logs | Supported | Supported |
| **OpenCode** | Local SQLite database and JSON session records | Supported | Supported |
| **Amp** | Local session logs | Supported | Supported |
| **GitHub Copilot** | Local session logs | Supported | Supported |
| **OpenClaw** | Local session logs | Supported | Supported |
| **Hermes Agent** | Local SQLite session database | Supported | Supported |
| **Droid** | Local session config and usage logs | Supported | Supported |
| **Pi / oh-my-pi** | Local JSONL session logs | Supported | Supported |
| **Zed** | Local thread / session records | Supported | Supported |

## Plan Quota Providers

Toki monitors live or cached subscription tier, usage/remaining percentage, and reset windows for the following providers:

- **Claude Code**: Read from the local statusline snapshot (no outbound network request).
- **Codex**: Queried from `chatgpt.com` using local OAuth credentials.
- **Cursor**: Queried from `cursor.com` / `www.cursor.com` using local Cursor session credentials.
- **Grok**: Queried from `cli-chat-proxy.grok.com` using local session credentials.
- **AntiGravity**: Queried over local loopback (`127.0.0.1`) using the local daemon's CSRF token.
- **Kimi Code**: Queried from `api.kimi.com` (with token refresh via `auth.kimi.com`).

## Counting & Aggregation Semantics

- **Cumulative Local History**: Normalized events are merged into monthly JSON shards (`usage/YYYY-MM.json`) by deterministic `event_id` using per-column maximums. Even when upstream rolling windows expire (such as Cursor's official Usage CSV), previously collected history is preserved.
- **Dynamic Cost Calculation**: Estimated cost is computed dynamically from normalized token columns (uncached input, output, cache read, cache creation, reasoning) against the built-in pricing catalog (`internal/pricing`) on read, so pricing updates immediately apply to historical views.
- **AntiGravity Hub Deduplication**: Reads user prompts and model replies from the local SQLite `steps` table, counting each independent conversation database once. Original session messages take precedence so branched/forked copies are never double-counted, and individual tool steps are not miscounted as separate sessions.
- **MCP Tool Calls**: Aggregated by MCP server name across full tool names, split `namespace`/`name` forms, and completed programmatic `exec` invocations. Tool capability listings and output echoes are excluded.
- **Skill Tokens**: Associates same-turn Codex token usage with Skills that were actually read or referenced (via static parsing of `SKILL.md` reads, shell reads, or skill mentions—no commands in logs are ever executed). When multiple skills participate in the same turn, tokens are attributed to each participating skill and should not be summed across skills to derive total spend.
- **365-Day Activity Heatmap**: Always generates the trailing 365 calendar days, leaving inactive days blank so column alignment, month labels, and active-day counts stay consistent.
