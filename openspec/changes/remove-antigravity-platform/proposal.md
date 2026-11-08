# remove-antigravity-platform

## Why

Antigravity 平台已不再使用：生产环境 **0 个 antigravity 账号**（仅剩 1 个空分组）。该平台占据 39 个 service 文件、12 个 pkg 文件、114 个非测试文件共约 7.1 万行代码，是仓库最大的单一平台实现，持续产生维护成本（每次架构改动都要同步适配）。

## What Changes

彻底移除 Antigravity 平台：

1. **代码删除**：`internal/pkg/antigravity/`（12 文件）、`internal/service/antigravity_*.go`（39 文件）、`internal/handler/` 中的 antigravity 分支、`/antigravity/*` 路由、平台常量与所有 switch 分支
2. **数据清理**：迁移删除 antigravity 分组与残留账号映射（生产仅 1 个空分组，无账号）
3. **能力影响**：
   - Gemini 协议仍由 `gemini` 平台的 `/v1beta` 原生供给承载（0.1.445 已恢复），不受影响
   - Antigravity 的 OAuth/Code Assist 相关能力一并移除
4. **前端**：账号/分组创建器移除 antigravity 选项，平台徽章/图标保留历史值渲染能力（避免旧数据报错）

## Impact

- Affected specs: 移除 `antigravity`、`antigravity-responses`；修改 `account-selection`、`model-catalog`
- Affected code: 约 114 个非测试文件、7.1 万行
- **Breaking**：`/antigravity/*` 端点全部 404；antigravity 平台账号/分组不再可创建
- 需迁移：清理 `groups` / `accounts` 中的 antigravity 记录
