## 1. Approval and dependency check

- [x] 1.1 `openspec validate retire-legacy-pricing-layers --strict`.
- [x] 1.2 User approves proposal + design. Phase 2 (observability) may proceed before the dependency cutovers land. — approved 2026-11-06 ("开工"); Phase 2 only.
- [ ] 1.3 Record dependency status: `unify-pricing-pipeline` 7.3 (pending — shadow live in prod since 2026-11-06, watching before cutover), `move-model-registry-to-db` 5.1–5.2 (pending — `model_pricing_source=dual` live, `pricing_pipeline=shadow`), and `update-openai-gpt55-fallback-pricing` release (0/21 tasks, not started).

## 2. Observability (incremental, no behavior change)

- [x] 2.1 `GET /api/v1/admin/pricing/resolution?model=&group_id=`: run the same `Resolve` the billing path uses and report per-layer data presence (registry / policy / file / static / catalog / fail-closed) plus the winning source; no charge is recorded. — `ModelPricingResolver.DescribeResolution`（service/pricing_diagnostics.go），层命中判定复用 `runtimeDataLookup`/`StaticLayerMatch`/`CatalogFallbackMatch`，与计费同源；`ChannelHandler` 暴露，路由 golden 已更新。管理端 UI：Models 页「解析诊断」弹窗（逐层表格 + 生效来源 + fail-closed 徽标）。
- [x] 2.2 Coverage audit job: dual dry-run that lists models which would change price, fail closed, or are live without a default `model_prices` row if the legacy layers were removed; unit test constructs a gap model and asserts it appears. — `GET /api/v1/admin/pricing/coverage-audit`；状态 ok / registry_only / price_differs / would_fail_closed / unpriced，问题条目进 entries，ok 计数进 summary；单测覆盖全部分类与 list 错误传播。UI 同弹窗内 coverage 审计面板。前端验证：`vue-tsc` + `vite build` 通过，vitest 无新增失败（既有 22 个基线失败与父提交一致）。
- [ ] 2.3 Record winning source on each charge — deferred to `unify-pricing-pipeline` 6.1（`usage_logs` 将加 `fx_mode` / `fx_rate` / `modifier_ids[]` / `unit_value` 列，source 字段随同列迁移落地，避免两次 schema 变更）。已核实现状：`usage_logs` 无任何溯源字段。

## 3. Data completeness gate

- [ ] 3.1 Generate the missing-default-row seeds with `scripts/gen_model_registry_seed.py` (no hand-written inserts) from the coverage audit output.
- [ ] 3.2 Migration applies the seeds idempotently; post-assertion: every live model has a default row and resolves to its pre-migration value.
- [ ] 3.3 Coverage audit re-run is empty before any retirement step.

## 4. Layer retirement (one step per release, dual dry-run + 24h soak each)

- [ ] 4.1 Delete the OpenAI static pricing layer: `openAIGPT5x*` constants, `matchOpenAIModel`, `matchByModelFamily`; gpt55-family tests rewritten to assert the registry resolves the same official values (depends on `unify-pricing-pipeline` 4.6 for the GPT-5.6 cache-write rule).
- [ ] 4.2 Delete the embedded catalog `fallback_pricing` block and `BillingService.getFallbackPricing`; bump catalog version; `skills/update-model-catalog/scripts/verify_catalog.py` stays green (depends on `move-model-registry-to-db` 5.2).
- [ ] 4.3 Delete the runtime pricing file layer: load/download/hot-reload in `PricingService` and the `pricing.fallback_file` config; migrate any non-pricing responsibility out first; update the prod deploy notes in `AGENTS.md` about `/app/resources`.
- [ ] 4.4 Delete `applyModelSpecificPricingPolicy` remnants once its rules are data (`unify-pricing-pipeline` 4.6); confirm via regression that previously verified prices (deepseek CNY official, Qwen/MiMo, the eight policy rows) are unchanged.

## 5. Switch consolidation and code removal (after a one-release soak)

- [ ] 5.1 Merge `pricing_pipeline` + `model_pricing_source` into one `pricing_source` switch; reject old values with 400; remove the `pricing.pipeline` config fallback.
- [ ] 5.2 Decide `model_registry_source` end state per design D4 (remove the switch once boot migrations guarantee the DB; keep the file only as a disaster fallback loader) and implement.
- [ ] 5.3 Delete the legacy resolution chain: `PricingService` name-variant/family/prefix matching (post `move-model-registry-to-db` 3.5), `BillingService` legacy pricing chain, channel token-override legacy path, and their fixture files; the resolver keeps one readable resolution order.
- [ ] 5.4 Regression: `usage-billing-core` behavior-preservation fixtures (including OpenAI missing-pricing zero-cost settlement) pass unchanged; replay a sample of historical usage with byte-identical charges.

## 7. Deploy log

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
