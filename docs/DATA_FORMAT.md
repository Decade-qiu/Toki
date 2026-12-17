# Toki 本地数据格式

## 数据目录

默认数据目录位于本机应用支持目录下：

```text
~/Library/Application Support/Decade/
├── usage/
│   └── YYYY-MM.json
├── collector/
│   ├── antigravity-gm-cache.json
│   ├── canonical-hostname
│   ├── scan-cache.db
│   └── cursor-cache/
├── cursor-credentials.json
├── quota-cache.json
├── snapshot-cache.json
├── settings.json
└── logs/
```

开发或测试时可以通过环境变量 `DECADE_DATA_DIR` 覆盖根目录。应用目录权限为 `0700`，敏感数据与缓存文件权限为 `0600`。

## Usage 月份文件

规范化用量按月分片保存于 `usage/YYYY-MM.json`，每个文件包含：

- `schema_version`
- `month`
- `updated_at`
- `events`

每条事件仅保存规范化元数据与统计计数：

- 确定性 `event_id`
- 记录类型：`usage_bucket` 或 `session`
- Agent 来源
- 模型名称与模型家族
- 项目名称
- Session ID（仅 `session` 记录）
- 时间戳
- 输入、输出、缓存读取、缓存创建与推理 Token
- Skill 计数与关联 Token
- MCP Tool 调用计数
- Session 消息数、用户消息数与活跃时长
- 预估成本（美分），读取时按当前价格表根据 Token 列动态计算

系统**不会**保存提示词、回复正文、工具参数或工具输出内容。

### 写入与合并规则

- **原子替换**：月份文件采用同目录临时文件写入、`fsync` 落盘与原子替换，避免进程异常中断损坏已有数据。
- **本地解析缓存**：`collector/` 中的 `scan-cache.db` 与 `cursor-cache/` 仅用于避免重复解析大体积日志，不作为长期规范化数据源。
- **累积合并**：`usage/` 为累积历史而非单次扫描快照。部分来源（如 Cursor 官方用量 CSV）仅保留滚动窗口，因此每次扫描按 `event_id`（bucket 按 `(hostname, source, model, project, bucket_start)`，session 按 `(hostname, source, session_hash)`）合并进已有数据：重复观测逐列取最大值，本次扫描未出现但已落盘的历史记录保持不变。
- **历史重建**：如果解析器修正后需要抛弃已存旧结果，可运行 `make rebuild`（即 `./bin/decade rebuild`），仅根据当前磁盘上仍可见的日志重写历史分片。
- **动态成本重算**：预估成本不随历史行冻结，每次读取均按当前内置价格表从 Token 列重新计算，因此价格表更新会立即反映到全部历史统计中。
- **每日热力图**：Daily Activity 固定生成最近 365 个自然日，无使用量日期保留为空格，使年度视图列宽、月份标签和活跃天数与本地历史保持一致。

## 凭据与本地状态文件

`cursor-credentials.json`、`collector/canonical-hostname` 与 `collector/antigravity-gm-cache.json` 均创建于 Toki 自身数据目录内，文件权限为 `0600`。Toki 不读取也不导入其他统计工具的历史快照或数据目录。

## Quota Cache

`quota-cache.json` 保存每个服务商最近一次获取的套餐额度结果：

- Provider ID 与套餐名称
- 状态（正常、未登录、限流、错误等）
- 获取时间与缓存过期时间
- 使用比例、剩余比例与重置时间
- 脱敏后的错误摘要

任何访问令牌、Cookie 或刷新凭证均不会写入 `quota-cache.json`。
