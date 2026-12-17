# Toki

Toki 是一款面向 macOS 的本地 AI Agent 使用统计、套餐额度监测与可选代理管理菜单栏应用。

## 核心原则

- **纯本地存储**：所有 AI 使用历史、聚合结果与分析快照仅保存在本机，不依赖任何服务端数据库。
- **零遥测、零上报**：不上传用户使用记录、提示词、回复正文或跨工具汇总分析数据。
- **按需直连厂商额度接口**：仅在查询套餐额度（Claude、Codex、Cursor、Grok、Kimi 等）及拉取 Cursor 官方用量 CSV 时发起白名单 HTTPS 请求。
- **本机隔离通信**：菜单栏界面与主进程仅通过受进程级会话 Cookie 保护的 `127.0.0.1` 回环地址通信。

更多技术细节见：
- [架构与开发说明](docs/DEVELOPMENT_PLAN.md)
- [数据源支持](docs/SOURCE_SUPPORT.md)
- [本地数据格式](docs/DATA_FORMAT.md)
- [网络与安全策略](docs/NETWORK_POLICY.md)

## 主要特性

### 用量采集与本地分析

- **多来源日志解析**：内置本地解析器（`internal/agents`），支持 Claude Code、Claude App / Cowork、oh-my-claudecode、Codex、Cursor、Gemini CLI、AntiGravity（Hub / IDE / CLI）、Grok Build、Kimi Code、OpenCode、Amp、GitHub Copilot、OpenClaw、Hermes Agent、Droid、Pi / oh-my-pi、Zed 等主流 AI 编码工具。
- **双视图与多时间周期**：默认界面提供「概览」与「分析」两页，支持今日、近 7 天、近 30 天与全部历史切换，并提供经典样式布局；完整截图涵盖概览与分析两页内容。
- **细粒度指标**：展示总 Token、未缓存输入、普通输出、缓存读取/创建、单独报告的推理 Token、预估费用、活跃热力图，以及模型、项目、Agent、Skill、MCP 调用与会话用户消息统计。
- **累积历史存储**：按月分片写入本地 JSON 文件（目录权限 `0700`、文件权限 `0600`，支持 `fsync` 原子替换），配合本地 SQLite 增量扫描缓存避免重复解析大体积日志。重复扫描按事件主键逐列取最大值合并，不因外部滚动窗口过期而丢失已采集的历史；如需依据当前日志重新生成，可运行 `make rebuild`。
- **只存计数不存正文**：仅持久化规范化 Token、模型、项目、Session、Skill 与 MCP 计数，不保存提示词、回复正文或工具参数。

### 套餐额度监测

- 支持直接查询 Claude Code（本地 statusline 快照）、Codex、Cursor、Grok、AntiGravity（仅回环地址）和 Kimi Code 的套餐名称、已用/剩余额度与重置时间。
- 概览页中每个服务商默认展示两条主要额度（优先周额度，其次 5 小时额度），可展开查看更多；支持自定义排序、隐藏/显示以及菜单栏标题显示配置。
- 额度刷新采用本地缓存与后台异步更新策略，单个服务商故障或离线时不影响其余服务商及历史分析展示。

### 原生 macOS 菜单栏体验

- 使用原生 AppKit `NSStatusItem` 与 `NSPanel + WKWebView` 弹窗，支持桌面浮窗模式、全局快捷键、自动刷新、手动刷新与完整截图复制。
- 内置跟随系统 / 浅色 / 深色外观模式以及 8 套视觉主题配色（默认、深海蓝、琥珀暖纸、暮光紫、绯樱粉、森雾绿、北欧霜、极简灰），支持色卡预览并同步至代理管理界面。
- 应用图标母版位于 `packaging/Toki.png`，替换后可运行 `bash scripts/build_icon.sh` 重新生成 ICNS 和界面图标；菜单栏使用单色模板 `ui/assets/toki-template.png`。

### Proxy 管理（可选 Gemini 代理）

可通过顶部工具栏的 **代理 / Proxy** 入口、设置页中的 **Proxy 管理** 卡片，或右键点击菜单栏图标选择 **Proxy Management…** 打开多标签代理管理界面（与当前外观、主题和语言自动同步）：

- **概览**：代理总开关、一键启动/切换 Gemini、应用规则卡片（管理 Gemini 的 TCP 443 转发规则）、实时转发会话统计、Gemini 认证状态及上游 SOCKS5/TUN 状态速览。
- **配置**：展示上游代理网关（含本机握手测试）、当前转发规则策略（`GeminiProxy-Phase1`）、自动化开关（「跟随 Gemini 自动启停」）以及环境自检（ProxyBridge 签名、Gemini 签名、Clash TUN 与 SOCKS5 握手）。
- **日志**：查看并清空内存中保留的最近 40 条事件。

使用前置条件（仅查看用量与额度时无需安装任何代理组件）：

1. 保持本机 Clash Party 运行并关闭 TUN，确认本机混合端口为 `7890`。
2. 确认 `/Applications/Gemini.app` 与 `/Applications/ProxyBridge.app` 均已安装，并在系统设置中允许 ProxyBridge 网络扩展（已验证 ProxyBridge 4.3.0）。请勿同时运行 ProxyBridge 主程序或其他改写同一网络扩展规则的 CLI。
3. 在「概览」点击「开启代理并打开 Gemini」，Toki 会先校验应用签名、本机 SOCKS5 握手与 TUN 状态，确认仅加载单条转发规则后再启动 Gemini。
4. 可在「配置」中开启「跟随 Gemini 自动启停」（仅在 Toki 运行时生效，手动停止后同一 Gemini 会话内不会反复拉起）。
5. 关闭代理开关或正常退出 Toki 时会自动停止其代理子进程并撤销转发规则。

详细边界见 [网络与安全策略](docs/NETWORK_POLICY.md)。

## 构建与开发

环境要求：macOS 13 或更高版本、Go 1.26.3+、包含 Swift 5.9+ 工具链的 Xcode（Swift 模块源码位于 [proxy](proxy)，随主程序一起链接）。

```bash
make test    # 运行 Swift、Go 与前端单元测试
make build   # 编译主程序 bin/decade（启用 cgo）
make app     # 构建并 ad-hoc 签名 dist/Toki.app
make scan    # 执行一次命令行增量扫描并输出 JSON
make run     # 启动菜单栏应用
```

### 数据目录与调试命令

默认本机数据目录：

```text
~/Library/Application Support/Decade/
```

开发和测试时可通过环境变量 `DECADE_DATA_DIR` 指向隔离目录。

常用调试参数：

- `./bin/decade serve`：仅启动本地 Web 界面用于接口与前端调试。
- `./bin/decade rebuild`：丢弃已存历史分片，按当前本机日志重新生成。
- `./bin/decade --check`：检查 ProxyBridge/Gemini 签名、TUN、SOCKS5 握手与认证时间可读性。
- `./bin/decade --render /绝对路径/已有空目录`：渲染四张模拟代理状态预览图。
- `./bin/decade --test-cycle`：执行一次完整的规则加载与撤销自检（需先退出其他代理控制程序）。
- `./bin/decade --start --background --diagnose`：启动菜单栏、开启代理并输出脱敏诊断日志。

原生界面集成验证（需在已登录的 macOS 桌面会话中运行）：

```bash
bash scripts/check_menubar.sh  # 验证原生状态项、图标、点击与重启流程
make test-native               # 验证菜单栏与默认/经典界面的代理入口及交互
```

## 许可

Apache License 2.0，见 [LICENSE](LICENSE)；第三方组件说明见 [NOTICE](NOTICE)。
