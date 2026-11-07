# centralize-implicit-state-machines

## Why

全仓普查发现 33 台隐式状态机（详见 2026-11-07 普查报告）：状态集合无常量/转移无中心、多字段+时间戳现场推导、Go 与 SQL 双实现漂移、读侧改写、以及"只在读侧出现的死值"。唯一例外是 `UsageSettlement`（有集中转移表），作为整改模板。当前最危险的单点是**账号可调度性**：Go 谓词、BulkUpdate SQL、model_registry 裸 SQL 三处重复实现已经漂移——ops 看板内联版漏掉了 `IsQuotaExceeded`，配额打穿的 API Key 型账号会被看板显示为"可用"。

## What Changes

按风险分四批（不碰运行时内存/Redis 层的多实例语义，另立后续提案）：

1. **批1 可调度性谓词统一**：ops 看板复用 `IsSchedulable`（修复漏掉的配额检查）；为 BulkUpdate SQL 谓词与 Go 谓词补等价性对齐测试并注释指向唯一事实源。
2. **批2 死值清理**：API key `expired`（无写入点）、订阅 `suspended`（无写入点）、兑换码 `disabled`（无出处）——先查 DB 存量，无存量则从常量与读分支删除；有存量则先迁移。
3. **批3 管理员状态写入白名单**：账号/API key 的管理员更新接口拒绝非法状态字符串（oneof 校验）。
4. **批4 配额 fixed 模式对齐**：Go 现算周期与 SQL 信落库 `quota_daily_reset_at` 二选一对齐（以落库值为准，保存/更新路径保证新鲜度）。

## Impact

- Affected specs: account-scheduling（新增对齐要求）、api-keys、subscriptions、redeem-codes
- Affected code: `internal/service/ops_account_availability.go`、`internal/domain/account_entity.go`、`internal/repository/account_repo.go`、`internal/service/api_key_service.go`、`internal/service/subscription_service.go`、`internal/service/redeem_service.go`、`internal/handler/admin/`
- 不改运行时内存状态机（codex turn state、熔断 fast-path、sticky epoch 等）——多实例语义单独提案
