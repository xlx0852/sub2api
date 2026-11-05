# Change: Retire the legacy pricing layers after the registry cutover

## Why

一个价格的数字今天有 7 个可能的落点（`model_prices` 注册表、售价策略行、`/app/data/pricing`
运行期文件、运维自撰 alias 文件、8 个 OpenAI 静态常量、内嵌 catalog `fallback_pricing`、
`price_cost`），行为开关有 3 个且多级回落（`pricing_pipeline` 设置→config→legacy、
`model_pricing_source`、`model_registry_source`），解析链拆在 8 个文件约 5500 行里，
没有任何一处能看全优先级。这个结构已经付出了三次实际代价：

- `gpt-5.5` 一直按 `gpt-5.4` 的静态常量结算（官方价为其 2 倍/12 倍）——静态层短路了
  catalog，两层兜底打架时错的那层赢（见 `update-openai-gpt55-fallback-pricing`）；
- 生产运维 alias 文件自引用解析失败后**静默**落到静态层，没人知道生效层是哪层；
- 每接一个新模型家族要同步改 Go 常量、`matchOpenAIModel` 分支、特设补丁和 catalog
  共 3-4 处。

`unify-pricing-pipeline`（11 层→L1-L5）和 `move-model-registry-to-db`（注册表落库 +
dual 双算）定义了终点架构，但两者都以「切换开关、保留 legacy 一个版本」结束；**没有任何
change 负责之后删掉旧层**。本 change 认领这段收尾：先让生效层可观测，再分阶段退役静态
常量层、catalog `fallback_pricing` 与运行期文件层，收敛开关，最后删除 legacy 解析链代码。

## What Changes

- **生效层可观测性**（可先行，不依赖切换）：新增管理端诊断——对任意 model+group 报告
  每一层是否有数据、哪层生效；附带 coverage 审计：列出「若今天删除 legacy 层会改价或
  fail-closed」的模型清单，作为数据补齐与切换的依据。
- **数据补齐闸门**：所有在售模型必须有 `model_prices` 默认行（`group_id IS NULL`），
  缺口由 coverage 审计驱动补齐（迁移 216 已种 69 条默认价，缺口预期很小）。
- **退役静态常量层**：删除 `openAIGPT5xFallbackPricing` 系列 8 个常量、
  `matchOpenAIModel`、`matchByModelFamily` 及 `applyModelSpecificPricingPolicy` 残留
  （后者待 `unify-pricing-pipeline` 4.6 把 GPT-5.6 规则数据化之后）。
- **退役 catalog `fallback_pricing`**：删除 `getFallbackPricing` 与内嵌目录中的
  `fallback_pricing` 块；注册表默认行是唯一兜底。`update-openai-gpt55-fallback-pricing`
  仍先落地（它修的是当下生效层的正确性），本 change 之后其常量层随层退役。
- **退役运行期文件层**：删除 `/app/data/pricing` 热加载、远程下载与
  `pricing.fallback_file` 配置（`unify-pricing-pipeline` 2.5 已把两份快照合并为内建
  默认数据，届时文件层不再有职责）。
- **开关收敛**：soak 期结束后，`pricing_pipeline`、`model_pricing_source` 与
  `pricing.pipeline` config 回落合并为一个开关面；`model_registry_source` 处理见
  design.md D4。旧值返回 400。
- **删除 legacy 解析链代码**：`PricingService` 的名称变体/家族/前缀匹配（约 1200 行）、
  `BillingService` legacy 取价链、渠道 token 覆盖 legacy 路径及对应 fixture，在统一
  切换后一个 release 的 soak 窗口结束时删除。行为保持由 `usage-billing-core` 既有
  scenario 约束。
- **文档同步**：`AGENTS.md` 生产部署注记（`/app/resources` 定价文件）、
  `docs/ARCHITECTURE.md`、`model-catalog` spec 中随层退役而失效的表述。

## Impact

- Specs: 新能力 `pricing-sources`（来源唯一性、fail-closed、可观测性、开关面）；
  `model-catalog` 的 Qwen/MiMo 定价 requirement 改为经注册表解析（值不变）。
- Code: `pricing_service.go`（大幅缩减）、`billing_service.go`（fallback 链删除）、
  `model_pricing_resolver.go`、`channel_service.go`（legacy 覆盖路径）、设置端点、
  新增诊断端点与 coverage 审计；删除相关测试 fixture。
- Data: 不新增表；`model_prices` 默认行按审计结果补数。
- 风险控制：每步退役前跑 dual 比对（复用 `pricing_source.mismatch` 机制）+ coverage
  审计清零 + 一个 release 的回滚窗口；任何一步都可独立回退。
- 前置依赖：`unify-pricing-pipeline` 7.3（unified 切换）、
  `move-model-registry-to-db` 5.1–5.2（db/model_prices 切换）与各自 soak；
  `update-openai-gpt55-fallback-pricing` 先于本 change 落地。

## Approval Gate

Implementation must not begin until this change passes `openspec validate --strict` and
the user approves the proposal and design. Phase 1（可观测性）为纯增量，可在依赖切换完成
前先行批准实施。
