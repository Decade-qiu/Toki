# Toki 架构与开发说明

## 1. 产品目标与边界

Toki 是一款面向 macOS 的纯本地菜单栏应用，核心职责包括：

1. 读取本机各类主流 AI 编码 Agent 的使用日志与会话记录。
2. 在本地完成去重、累积存储、多周期聚合、趋势与分布分析。
3. 通过白名单 HTTPS 客户端直连各 AI 厂商额度接口，展示套餐名称、已用/剩余额度及重置时间。
4. 提供轻量原生的菜单栏弹窗、桌面浮窗与可选的 Gemini 代理管理面板。

### 数据与安全边界

- **允许的出站请求**：各 AI 厂商额度查询接口、必要的厂商 OAuth 令牌刷新接口、Cursor 官方用量 CSV 拉取，以及本机 `127.0.0.1` 的 AntiGravity 服务与可选 SOCKS5 握手检测。
- **严格禁止的行为**：
  - 不向任何服务端上传本地 Agent 日志、Token 汇总、项目分布、模型使用、Skill/MCP 或会话数据。
  - 不引入账号体系、远程排行榜、云端分析服务、遥测埋点或自动崩溃上报。
  - 不在日志、诊断输出或前端接口中暴露访问令牌、Cookie、Refresh Token 或对话正文。

## 2. 技术架构

- **主程序与业务核心**：Go（启用 cgo，用于 SQLite 增量扫描缓存与 Cocoa 原生层桥接）。
- **macOS 菜单栏与弹窗层**：Objective-C / Cocoa（`NSStatusItem`、`NSPanel + WKWebView`、全局快捷键）。
- **可选代理管理模块**：Swift / SwiftUI（`proxy/Sources/DecadeGemini`，静态链接进主二进制）。
- **前端资源**：内嵌 HTML / CSS / JavaScript 与本地字体，无外部静态资源依赖。
- **本地服务**：仅监听 `127.0.0.1` 随机端口，采用进程级随机令牌、HttpOnly Strict Cookie、Origin 校验与严格 CSP。
- **持久化存储**：按月分片的本地 JSON 文件（`0700` / `0600`、原子替换）+ 本机 SQLite 增量解析缓存。

```mermaid
flowchart LR
    L["本地 Agent 日志"] --> P["internal/agents"]
    P --> C["internal/collector"]
    C --> D["internal/store/localfiles"]
    D --> A["internal/analytics"]

    K["本地厂商凭证"] --> Q["internal/providers"]
    Q --> S["internal/security (Allowlist + Proxy)"]
    S --> R["厂商额度 API"]
    R --> QC["quota-cache.json"]

    A --> M["internal/menubar"]
    QC --> M
    M --> H["internal/server (127.0.0.1)"]
    H --> W["NSPanel + WKWebView"]
    W -.-> GP["proxy (SwiftUI 代理管理)"]
```

## 3. 目录结构

```text
.
├── cmd/
│   └── decade/                 # 主程序入口（menubar / scan / rebuild / serve / 诊断参数）
├── internal/
│   ├── agents/                 # 各主流 AI Agent 本地日志解析器、去重与 SQLite 增量缓存
│   ├── analytics/              # 多周期统计、热力图、趋势、模型/项目/Skill/MCP 分布计算
│   ├── application/            # 刷新协调、扫描与额度汇聚、快照缓存管理
│   ├── atomicfile/             # fsync 与原子替换文件写入
│   ├── collector/              # 采集器抽象与 AgentLogs 适配层
│   ├── config/                 # 本地数据目录与权限初始化
│   ├── domain/                 # UsageEvent、QuotaCard 等核心领域模型
│   ├── menubar/                # 菜单栏视图模型、标题格式化与用户设置持久化
│   ├── platform/macos/         # AppKit 状态项、NSPanel/WKWebView 桥接、快捷键与重启
│   ├── pricing/                # 本地模型家族分类与版本化价格目录
│   ├── providers/              # Claude / Codex / Cursor / Grok / AntiGravity / Kimi 额度客户端
│   ├── security/               # 出站 Host 白名单、HTTPS 校验与系统/环境变量代理支持
│   ├── server/                 # 127.0.0.1 本地 HTTP 服务与会话鉴权
│   └── store/localfiles/       # 按月 JSON 分片存储与幂等合并
├── packaging/                  # Info.plist、应用图标母版与 ICNS 资源
├── proxy/                      # SwiftUI Proxy 管理面板、ProxyBridge CLI 控制与自检
├── scripts/                    # 原生编译、App 打包签名、图标生成与原生集成检查脚本
├── ui/                         # 嵌入前端资源（默认/经典双布局、主题、多语言与前端测试）
└── docs/                       # 架构、数据格式、数据源支持与网络策略文档
```

## 4. 核心设计要点

### 增量扫描与累积存储

- `internal/agents` 为每个解析来源维护本地 SQLite 扫描缓存，记录文件路径、修改状态与解析版本，避免重复扫描未变更的大体积历史日志。
- `internal/store/localfiles` 以月份为单位管理 `YYYY-MM.json`，写入时使用同目录临时文件加 `fsync` 原子替换，并按 `event_id` 逐列取最大值合并。
- 估算费用在读取时依据 `internal/pricing` 动态重算，修正价格表后无需重写历史分片。

### 额度刷新与容错

- 采用 stale-while-revalidate 策略：打开弹窗时立即渲染本地缓存快照，后台异步刷新各服务商额度。
- 单个服务商超时、限流、未登录或响应结构变更时独立降级，保留最近一次成功结果并标注时间，不阻塞界面和其他服务商。
- 所有公网额度客户端强制通过 `internal/security.AllowlistTransport` 校验协议与 Host（包括重定向目标）。

### 原生界面与主题体系

- 默认界面提供「概览」与「分析」双页，同时保留经典单页布局，两者共享同一套本地设置和 8 套内置视觉配色主题。
- 菜单栏原生层通过固定状态项标识与嵌入 `Info.plist` 保证 macOS 及菜单栏管理工具可稳定记住图标位置。
- SwiftUI 代理管理页面直接宿主在原生弹窗容器内，实时同步浅色/深色外观、视觉配色与界面语言。

## 5. 测试与验证

项目包含四层测试与校验：

1. **Go 单元测试**（`go test ./...`）：覆盖日志解析、增量缓存、去重合并、周期与时区边界、模型价格匹配、出站白名单与代理解析、额度响应容错以及本地会话安全。
2. **Swift 单元测试**（`cd proxy && swift test`）：覆盖 ProxyBridge 规则校验、事件解析与 Gemini 认证日志提取。
3. **前端单元测试**（`cd ui/assets && node --test app.test.mjs legacy.test.mjs`）：覆盖默认/经典布局渲染、主题与语言同步、额度分组展开、设置持久化回滚及原生桥接协议。
4. **桌面原生集成测试**（`make test-native`）：在登录桌面会话下验证原生菜单栏状态项、重启流程与弹窗代理页交互。

## 6. 后续规划

- 扩展更多主流开源与桌面 AI Agent 的本地日志解析支持。
- 在 Proxy 管理配置页支持多上游代理配置与自定义端口。
- 持续跟进各厂商额度接口与本地日志格式的演进并补充脱敏回归测试。
- 提供更完善的本地历史归档、导出与数据保留周期控制。
