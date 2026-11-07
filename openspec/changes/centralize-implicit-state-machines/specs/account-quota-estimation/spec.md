## ADDED Requirements

### Requirement: Fixed quota period SHALL resolve from one persisted source

API Key 型账号的 fixed 配额周期 SHALL 以落库的 `quota_daily_reset_at` / `quota_weekly_reset_at` 为唯一判定基准；
Go 侧（isFixedDailyPeriodExpired 等）与 SQL 侧（dailyExpiredExpr/weeklyExpiredExpr）SHALL 读取同一字段，
保存与更新路径 SHALL 保证该字段随配置变更保持新鲜（复用 NormalizeFixedQuotaWindows / ComputeQuotaResetAt）。

#### Scenario: Go 与 SQL 判定不分歧

- **WHEN** 某账号的 fixed reset_at 已落库且配置未再变更
- **THEN** Go 侧周期过期判定与 SQL 递增时的重置判定对同一时刻给出一致结论
