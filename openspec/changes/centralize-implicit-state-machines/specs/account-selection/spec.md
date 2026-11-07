## ADDED Requirements

### Requirement: Schedulability predicate SHALL have a single source of truth

账号是否可参与调度 SHALL 由 `Account.IsSchedulable`（`internal/domain/account_entity.go`）唯一定义：
active + schedulable 标志 + 无生效的 overload/rate-limit/temp-unschedulable 冷却 + （API Key 型账号）配额未超限。
任何其它消费方（运维看板、SQL 预筛、缓存快照）必须与该判定保持口径一致，或作为其保守预筛（只会更严，不会更松）。

#### Scenario: 运维看板可用性与调度判定一致

- **WHEN** 某 API Key 型账号 `quota_daily_used >= quota_daily_limit` 且其余条件均满足调度
- **THEN** 运维看板的平台/分组可用性统计将其计为不可用（与 `IsSchedulable` 一致）
- **AND** 不再出现"看板显示可用、调度器拒绝"的口径漂移

#### Scenario: BulkUpdate SQL 谓词与 Go 谓词等价

- **WHEN** 对 (status, schedulable, 封号终止记录) 的样本矩阵逐一执行 BulkUpdate
- **THEN** 落库后的 `schedulable` 值与 `IsSchedulable` 在同一样本上的判定完全一致
