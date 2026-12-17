# Toki 数据源支持

## 本地用量解析来源

| 数据源 | 采集方式 | Session 统计 | 状态 |
|---|---|---|---|
| Claude Code / Claude App / Cowork / oh-my-claudecode | 本地会话日志与 JSONL 记录 | 支持 | 已支持 |
| Codex | 本地 rollout / session 日志（含 `.jsonl.zst` 归档） | 支持 | 已支持 |
| Cursor | 官方 Usage CSV、Workspace 与 Hooks 日志 | Workspace / Hook 可用时支持 | 已支持 |
| AntiGravity Hub / IDE / CLI | 本地 `conversations/*.db`（按请求跨会话去重）与 CLI 日志 | 按会话库统计，自动去除分支复制消息 | 已支持 |
| Gemini CLI | 本地会话日志 | 支持 | 已支持 |
| Grok Build | 本地会话与用量日志 | 支持 | 已支持 |
| Kimi Code | 本地会话日志 | 支持 | 已支持 |
| OpenCode | 本地 SQLite 数据库与 JSON 会话记录 | 支持 | 已支持 |
| Amp | 本地会话日志 | 支持 | 已支持 |
| GitHub Copilot | 本地会话日志 | 支持 | 已支持 |
| OpenClaw | 本地会话日志 | 支持 | 已支持 |
| Hermes Agent | 本地 SQLite 会话数据库 | 支持 | 已支持 |
| Droid | 本地会话配置与用量日志 | 支持 | 已支持 |
| Pi / oh-my-pi | 本地会话 JSONL 日志 | 支持 | 已支持 |
| Zed | 本地会话线程记录 | 支持 | 已支持 |

## 套餐额度来源

支持查询以下服务商的实时或缓存套餐额度：

- Claude Code（本地 statusline 快照）
- Codex
- Cursor
- Grok
- AntiGravity（本机回环服务）
- Kimi Code

## 统计口径说明

- **本地一体化采集**：所有解析器均编译在 `internal/agents` 中直接运行，解析结果经 Toki 规范化后写入本机月份 JSON 分片。
- **Cursor 滚动窗口**：Cursor 服务端会定期滚动清理早期 Usage CSV 记录；Toki 采用累积合并存储保留已经采集过的历史，不导入外部第三方快照。
- **AntiGravity Hub 会话去重**：从本地 SQLite 的 `steps` 表读取用户输入与模型回复的时间戳及消息标识，按独立会话库计数，优先保留原会话消息，分支继承的消息仅计一次，不将工具步骤或单次 Token 请求误算为会话数。跨天继续的会话会在最近一次消息所在窗口计入一次，历史消息总数与时长归属到会话开始时间。
- **MCP Calls**：按 MCP 服务名统计，支持 Codex 完整工具名、`namespace` 与 `name` 分列形式，以及经 `exec` 执行且有完成记录的程序化 MCP 调用；不会把可用工具清单或输出回显误算为调用。
- **Skill Tokens**：统计实际标记或读取 Skill 后、同一轮对话内可关联的 Codex 用量，支持静态 `tools.exec_command` 读取 `SKILL.md`、直接 shell 读取与 Skill 提及格式（仅做静态文本解析，不执行日志中的任何命令）。多个 Skill 同时参与时，同一批 Token 会分别关联给对应 Skill，不可简单相加作为总消耗；菜单栏优先展示关联 Token，悬停可查看调用次数。
