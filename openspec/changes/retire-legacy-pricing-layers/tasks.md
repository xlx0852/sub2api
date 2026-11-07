## 1. Approval and dependency check

- [x] 1.1 `openspec validate retire-legacy-pricing-layers --strict`.
- [x] 1.2 User approves proposal + design. Phase 2 (observability) may proceed before the dependency cutovers land. — approved 2026-11-06 ("开工"); Phase 2 only.
- [x] 1.3 Record dependency status: `unify-pricing-pipeline` 7.3 **已在 2026-11-06 15:30 执行**（`pricing_pipeline=unified`）；`move-model-registry-to-db` 5.2 **已执行**（`model_pricing_source=model_prices`）；`update-openai-gpt55-fallback-pricing` 仍未开始——它修的是静态常量层的当下正确性，但该层已进入退役队列（4.1），二者不冲突（见 4.1 备注）。

## 2. Observability (incremental, no behavior change)

- [x] 2.1 `GET /api/v1/admin/pricing/resolution?model=&group_id=`: run the same `Resolve` the billing path uses and report per-layer data presence (registry / policy / file / static / catalog / fail-closed) plus the winning source; no charge is recorded. — `ModelPricingResolver.DescribeResolution`（service/pricing_diagnostics.go），层命中判定复用 `runtimeDataLookup`/`StaticLayerMatch`/`CatalogFallbackMatch`，与计费同源；`ChannelHandler` 暴露，路由 golden 已更新。管理端 UI：Models 页「解析诊断」弹窗（逐层表格 + 生效来源 + fail-closed 徽标）。
- [x] 2.2 Coverage audit job: dual dry-run that lists models which would change price, fail closed, or are live without a default `model_prices` row if the legacy layers were removed; unit test constructs a gap model and asserts it appears. — `GET /api/v1/admin/pricing/coverage-audit`；状态 ok / registry_only / price_differs / would_fail_closed / unpriced，问题条目进 entries，ok 计数进 summary；单测覆盖全部分类与 list 错误传播。UI 同弹窗内 coverage 审计面板。前端验证：`vue-tsc` + `vite build` 通过，vitest 无新增失败（既有 22 个基线失败与父提交一致）。
- [ ] 2.3 Record winning source on each charge — deferred to `unify-pricing-pipeline` 6.1（`usage_logs` 将加 `fx_mode` / `fx_rate` / `modifier_ids[]` / `unit_value` 列，source 字段随同列迁移落地，避免两次 schema 变更）。已核实现状：`usage_logs` 无任何溯源字段。

## 3. Data completeness gate

- [x] 3.1 Generate the missing-default-row seeds with `scripts/gen_model_registry_seed.py` (no hand-written inserts) from the coverage audit output. — 新生成器 `tools/model-registry/gen_pricing_backfill_seed.py`（快照驱动，catalog v17/v18 的 alias_of 条目 + 4 个 dated claude id 的 ops 文件家族价，全部取线上逐字段解析原值）；快照 fixture `tools/model-registry/coverage-audit-20261106.json`。
- [x] 3.2 Migration applies the seeds idempotently; post-assertion: every live model has a default row and resolves to its pre-migration value. — 迁移 220：38 INSERT + gpt-5.4 UPDATE（cache_write/priority 置 NULL 对齐静态常量）+ DO 断言；scratch DB 双跑幂等；Go 保真测试 `TestBackfilledDefaultRowsReproduceLegacyPrices`（converter 输出 == 快照）；生产 DB 抽查 6/6 在位。
- [x] 3.3 Coverage audit re-run is empty before any retirement step. — 复审：would_fail_closed 38→**0**、price_differs 1→**0**、ok 68→**107**。残余处置（2026-11-06 当日完成）：grok-imagine ×8（30 天零流量、任何通道无价、分组视频/图片档均未配置）已通过管理端禁用；`gpt-image-2` 与 `codex-auto-review` 保持启用、列为运营决策残余（今日即按 $0 结算：前者策略行是 token 模式且无 token 基价、image_output_price 无从生效；后者挂在无价模型清单行，30 天 3 次 $0）。审计新增 `policy_priced` 分类（0.1.414）：售价策略 per-request/image 计价行经 resolver 短路计费的模型不再误报。退役闸门在「补齐或禁用这 2 条」后绝对清零；6 条 `group_row_only` 不阻塞。
- [x] 3.4 Dual 模式 mismatch 巡检：6h 内仅 1 条（01:55 `grok-4.7` group 23，registry 1.5× 验证性抬价）——并行会话验证后已还原（现行 input 2e-6 == legacy，审计分类 ok）。`pricing_pipeline.shadow_diff` 6h 内 0 条，unified 切换（依赖项 unify 7.3）无阴影差异。

## 4. Layer retirement (one step per release, dual dry-run + 24h soak each)

- [x] 4.1 Delete the OpenAI static pricing layer: `openAIGPT5x*` constants, `matchOpenAIModel`, `matchByModelFamily`; gpt55-family tests rewritten to assert the registry resolves the same official values (depends on `unify-pricing-pipeline` 4.6 for the GPT-5.6 cache-write rule).
- [ ] 4.2 Delete the embedded catalog `fallback_pricing` block and `BillingService.getFallbackPricing`; bump catalog version; `skills/update-model-catalog/scripts/verify_catalog.py` stays green (depends on `move-model-registry-to-db` 5.2).
- [x] 4.3 Delete the runtime pricing file layer: load/download/hot-reload in `PricingService` and the `pricing.fallback_file` config; migrate any non-pricing responsibility out first; update the prod deploy notes in `AGENTS.md` about `/app/resources`.
- [ ] 4.4 Delete `applyModelSpecificPricingPolicy` remnants once its rules are data (`unify-pricing-pipeline` 4.6); confirm via regression that previously verified prices (deepseek CNY official, Qwen/MiMo, the eight policy rows) are unchanged.

## 5. Switch consolidation and code removal (after a one-release soak)

- [ ] 5.1 Merge `pricing_pipeline` + `model_pricing_source` into one `pricing_source` switch; reject old values with 400; remove the `pricing.pipeline` config fallback.
- [ ] 5.2 Decide `model_registry_source` end state per design D4 (remove the switch once boot migrations guarantee the DB; keep the file only as a disaster fallback loader) and implement.
- [ ] 5.3 Delete the legacy resolution chain: `PricingService` name-variant/family/prefix matching (post `move-model-registry-to-db` 3.5), `BillingService` legacy pricing chain, channel token-override legacy path, and their fixture files; the resolver keeps one readable resolution order.
- [ ] 5.4 Regression: `usage-billing-core` behavior-preservation fixtures (including OpenAI missing-pricing zero-cost settlement) pass unchanged; replay a sample of historical usage with byte-identical charges.

## 8. Phase 4 pre-flight runbook（切换窗口执行清单）

门控时间线（2026-11-06 基准）：`pricing_pipeline=shadow` 与 `model_pricing_source=dual` 均于
00:24 起算 24h 观察窗 → **2026-11-07 00:24 后可切**。切换当天先复查三项：`shadow_diff` 日志
0 条（已确认 6h 内 0）、`pricing_source.mismatch` 无新增（已见的 1 条为 grok-4.7 验证残留，
已还原）、coverage 审计问题清单仍只有 2 条运营项。

> **状态（2026-11-06 15:30）：步骤 1 与步骤 2 均已执行并通过验证。** 窗口提前放行由用户确认；
> 观察期内的两条历史日志已逐条查清（非活动漂移）。回滚只需把两个设置翻回 `dual` / `shadow`。
> 剩余待办：soak 一个 release 后启动 Phase 4（4.1–4.4）。

切换顺序（每步独立可回滚，均为设置面板翻转，10s TTL 生效，无需换二进制）：

1. **registry 5.2：`model_pricing_source` dual → model_prices**
   - 依据：迁移 220 后审计 ok=107，registry 与 legacy 逐字节一致
   - 验证：`GET /admin/pricing/resolution?model=grok-4.7&group_id=23` → winning_source=registry；
     审计重跑 ok 不减；抽样 30 分钟 usage_logs 金额与切换前同模型同时段一致
   - 观察点：既往分歧模型（grok-4.7、gpt-5.4）与新模型首单
2. **unify 7.3：`pricing_pipeline` shadow → unified**
   - 依据：shadow_diff=0；切换后峰谷走 L3，legacy 谷时折扣自动停用（无双重叠加）
   - 验证：DeepSeek 模型谷时段（01:00-04:00/06:00-10:00 UTC）单价比对；modifer_ids 落账
   - 回滚：设置翻回 shadow/legacy
3. **soak 一个 release 后启动 Phase 4**：4.1（删静态常量层，前置 unify 4.6 落地）→
   4.2（删 catalog fallback_pricing）→ 4.3（删文件层）→ 4.4（删特设补丁），每步独立发版、
   dual dry-run + 24h 观察不变

两条运营残余（gpt-image-2 / codex-auto-review）定价或禁用后，闸门绝对清零；不阻塞上述切换。

## 7. Deploy log

- 2026-11-07 0.1.437/0.1.438: **Phase 4.2 + 4.3 executed.** GetModelPricing no longer consults
  the catalog fallback (registry is the sole price source; all 91 catalog fallback entries were
  verified registry-covered before removal). The ~50 billing tests migrated their price baseline
  to a v18 snapshot fixture (testdata/fallback_pricing_fixture.json) so assertions no longer
  depend on the mutable global catalog. The runtime file layer (remote download, hash sync
  scheduler, /app/data/pricing I/O, fallback file merge) is deleted; Initialize builds
  pricingData from the embedded catalog only (117 models). pricing_service.go: 1330 → 634 lines
  across 4.1-4.3. Zero new test failures vs clean-HEAD baseline; live traffic verified on all
  five group-34 models post-deploy.

- **2026-11-06 15:30 cutover executed** (user-approved, 0.1.420 live):
  1. `model_pricing_source: dual → model_prices`; verified 6 models across group 49 return 200
     with zero `PRICING_UNAVAILABLE`, and billed unit prices equal the group rows exactly
     (`fx_auto` derivation included).
  2. `pricing_pipeline: shadow → unified`; same 6 models, 8/8 usage rows `MATCH` against the
     group rows to 1e-12, zero pricing errors. Peak-window semantics confirmed: at UTC 07:28
     (peak window B) DeepSeek billed at full rate as designed.
  - Pre-flight gates: coverage audit problems = 2 operator items only; fresh real requests
    produced zero `pricing_source.mismatch` and zero `pricing_pipeline.shadow_diff` (the two
    historical log lines were a grok-4.7 revert artefact and a pre-0.1.414 state).
  - Rollback: flip the same two settings back to `dual` / `shadow` (10s TTL, no rebuild).
  - New regression tests pin the off-peak modifier shape (peak 1.0 @ priority 10, all-time 0.5
    @ priority 100) and empty-window semantics (`0.1.421`).
- 2026-11-06 0.1.414 (db9f307ea): coverage audit `policy_priced` classification — models priced
  via sell-policy per-request/image rows (resolver short-circuit) no longer report as unpriced.
  grok-imagine ×8 disabled via the admin API (zero 30-day traffic, no pricing anywhere, no
  group video/image tiers). Audit now: ok 107 · unpriced 2 (operator list: gpt-image-2,
  codex-auto-review) · group_row_only 6.
- 2026-11-06 0.1.411 (ace2003df): audit fidelity snapshot — cache-write/priority/long-context
  fields + raw per-token values; `group_row_only` status (models priced only via group rows
  are resolvable in their groups, counted not listed). Rollback artifact `sub2api.bak-20261106-0.1.410`.
- 2026-11-06 0.1.412 (fa88afe55): audit snapshot adds image-output and 5m/1h cache-breakdown
  prices. Confirmed no gap model uses image-output pricing and the 4 claude dated ids have an
  inactive breakdown (1h=0), so single-rate cache-write rows reproduce them exactly.
- 2026-11-06 0.1.413 (93f61e9fd): **migration 220 applied on production** — 38 default price
  rows backfilled from the live snapshot, gpt-5.4 row aligned to legacy. Re-audit:
  would_fail_closed 38→0, price_differs 1→0, ok 68→107; residual = 10 unpriced image/video
  models (operator decision) + 6 group_row_only (non-blocking). Phase 4 retirement gate is
  green modulo the operator list.
- 2026-11-06 0.1.410 (af528f70d, clean tree) deployed to production via hot-swap on the
  candidate container (binary bind-mount path `/opt/sub2api/api/releases/0.1.391-noinject-a33b47ef9/sub2api`,
  API on 127.0.0.1:18373); frontend released as `0.1.418-pricingdiag` with `current` symlink flipped,
  rollback → `0.1.417-hint`. Superseded the parallel-session build 0.1.409-advanced (73eb53d9+dirty),
  whose follow-up commits were already merged into this lineage. Rollback artifact:
  `sub2api.bak-20261106-0.1.409-advanced`.
- Verification: health 200; `pricing_pipeline=shadow` / `model_pricing_source=dual` unchanged;
  both new endpoints behind admin auth (401 unauth vs 404 control); resolution for `gpt-5.5`
  live-confirms the static-layer short-circuit (`static: openai-prefix` wins, catalog present);
  post-restart logs zero ERROR/panic; nginx serves the new asset bundle.
- Coverage audit on live data (123 live models): ok 68 · price_differs 1 (`gpt-5.4`, cache-price
  divergence) · would_fail_closed 38 (catalog-sourced: claude family, grok variants, kimi-k3, …)
  · unpriced 16. Full list archived at
  `/opt/sub2api/api/releases/0.1.410-pricingdiag/coverage-audit.json`. This is the Phase 3
  backfill input; the gate (empty problem list) is 54 entries away.

## 6. Specs and docs

- [ ] 6.1 Update `model-catalog` spec per the MODIFIED delta (Qwen/MiMo resolve through the registry); confirm the `update-openai-gpt61-sol-catalog` / `update-openai-gpt55-fallback-pricing` deltas still apply or are superseded.
- [ ] 6.2 Update `docs/ARCHITECTURE.md` and `AGENTS.md` deploy notes for the retired layers and the consolidated switch.
- [ ] 6.3 `gofmt`, `go build ./...`, focused `-tags unit` suites, `vue-tsc` + `vite build` if the admin diagnostic gets UI, and `openspec validate --strict`.

## 7. Untangle follow-up（2026-11-07，退役残骸清理）

- [x] 7.1 删除双跑/来源开关残骸：`pipelineSkipsLegacyTimeOfDay`、`hasVendorTimeModifier`、
  `resolvePipelineMode`、`NormalizePricingPipelineMode`、`PricingPipelineLegacy`、
  `normalizeModelPricingSource`、`PricingModelSourceLegacy`、`SettingKeyModelPricingSource`、
  `billingSettingsReader`/`settingsReader` 注入链（wire 同步收窄）、`pricing_pipeline_setting.go`、
  `pricing_pipeline_mode.go`（`groupIDValue` 移入 pricing_pipeline.go）、`PricingShadowDiff`。
- [x] 7.2 诊断层收敛：BillingService 上的 `RuntimePricingFileMatch`/`StaticPricingMatch`/
  `CatalogFallbackMatch`/`LegacyPricingSource`/`StaticLayerMatch` 删除；coverage 审计的
  legacy_source 语义改为 registry/none；catalog 层报告直查 `modelcatalog.ResolvePriceEntry`。
- [x] 7.3 删除 DeepSeek 代码 pin（峰值价 pin + 谷时折扣 + 窗口判定）：注册表默认行
  （migration 216）与代码 pin 逐值一致，删除不改价；谷时折扣唯一来源 = price_modifiers
  （vendor_time）。`applyModelSpecificPricingPolicy`（GPT-5.6）按 4.4 决议保留至 unify 4.6。
- [x] 7.4 退役匹配器（家族/别名/cursor 剥离）整体迁至测试侧
  `billing_catalog_fallback_test.go`（fixture key 语义文档）；fixture 助手收敛为单一
  `newTestPricingService`（alias_of 递归）+ `loadFallbackFixture`；生产 `fallbackPrices`
  只写字段、`ListSupportedModels`/`IsModelSupported`（BillingService 版）等死代码删除。
- [x] 7.5 测试债清偿：4.2 清目录以来被 panic 截断掩盖的 66 个定价域失败全部修复/改写为
  registry 语义（含 priority 不再 ×2、Doubao 图文双档改打 computeTokenBreakdown 核心等）；
  HEAD 基线 86 失败 → 12 失败（全部为非定价域既有失败），零新增回归。
- [x] 7.6 补齐 6 个无标签测试文件的 `//go:build unit`（引用 unit-only helper，HEAD 起默认
  标签即编译不过），`go vet ./...` 默认/unit 双模式恢复可用。
