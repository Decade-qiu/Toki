# Toki 网络与安全策略

## 核心原则

Toki 仅在获取套餐额度（及 Cursor 官方用量 CSV）时直接请求对应 AI 厂商接口，绝不会将本地使用历史、提示词正文或本地分析结果上传至任何分析服务。

所有公网 Provider 请求必须经过 `internal/security.AllowlistTransport`：

- 只允许 HTTPS 协议。
- 只允许对应 Provider 显式声明的目标 Host。
- 重定向后的目标 Host 会再次执行白名单校验。
- 未知 Host 默认拒绝。

## 代理支持

出站请求会按顺序读取环境变量代理（如 `HTTPS_PROXY`）与 macOS 系统代理设置；两者均未配置时直连。系统代理配置每 30 秒重新读取一次，切换代理无需重启应用。

读取 macOS 系统代理的原因在于从访达或登录项启动的 GUI 进程不会继承 shell 环境变量。走本地代理不会扩大令牌暴露面：对于 HTTPS 目标，代理仅看到 `CONNECT host:port`，TLS 在客户端与 AI 厂商之间端到端终结并正常校验证书，请求头中的认证凭证与响应体对代理不可见。Host 白名单始终针对目标请求 URL 校验，与连接路由无关。

出于安全考虑，不支持 PAC 自动代理脚本求值；若系统仅启用 PAC 且未配置固定 HTTPS 代理地址，则按直连处理。

## Gemini Mac 客户端的可选转发

- 该功能与额度查询完全解耦。打开代理页或代理运行期间，Toki 会对本机 `127.0.0.1:7890` 执行最小化 SOCKS5 握手检测（仅交换协议版本与认证方式）。
- 启用后，Toki 通过标准输入将固定规则配置传递给本机已签名的 ProxyBridge CLI，由其网络扩展仅转发 `com.google.GeminiMacOS` 发往非回环地址的 TCP 443 连接。UDP、DNS 代理、回环流量及其他进程均不在转发范围内。Toki 不修改系统代理、TUN 开关、系统证书或 Gemini 登录配置。
- ProxyBridge 网络扩展拥有系统级网络权限，其与 Clash 各自的日志、出口规则和保留策略由对应软件管理。请勿同时运行多个控制同一网络扩展的程序。
- Toki 仅读取 Clash Party 工作配置中的 TUN 开关状态以及 Gemini 诊断日志中的认证时间与结果。代理面板中的事件列表仅保存在内存中，不会落盘；原生界面与本地网页之间仅传递状态枚举，不提供通过 HTTP 修改或加载代理规则的接口。

## 出站目的地清单

| Provider | Host | 用途 | 携带内容 |
|---|---|---|---|
| Codex | `chatgpt.com` | 查询订阅套餐额度 | Codex OAuth Token、Account ID |
| Cursor | `cursor.com`、`www.cursor.com` | 查询订阅套餐额度及官方 Usage CSV | Cursor Session Token |
| Grok | `cli-chat-proxy.grok.com` | 查询月度额度和套餐 | Grok Session Token |
| Kimi Code | `api.kimi.com` | 查询套餐额度 | Kimi OAuth Access Token |
| Kimi Code | `auth.kimi.com` | 刷新过期凭证 | Kimi OAuth Refresh Token |
| AntiGravity | `127.0.0.1` | 查询本机 Agent 服务额度 | 仅本机 CSRF Token |

Claude Code 默认从本机 statusline 快照读取额度，不产生公网请求。所有公网 Provider 客户端均使用固定 Host 白名单，AntiGravity 仅允许回环地址。

用量采集除 Cursor 官方 Usage CSV 外均只读取本机文件。Cursor 用量 CSV 与套餐额度请求仅从 Toki 自身目录的 `cursor-credentials.json`、Cursor Desktop 或 Cursor Agent 的本地登录状态读取令牌，不访问其他统计工具的数据目录。

## 明确禁止

- 任何形式的使用数据上报接口。
- 任意遥测、埋点与远程崩溃上报。
- 将提示词、回复正文、本地项目内容或跨 Agent 汇总数据附加到 Provider 额度请求中。

新增任何 Provider 时，必须同步更新本文档及 Host 白名单单元测试。
