# Design: Retire the legacy pricing layers

## Context

`unify-pricing-pipeline` 与 `move-model-registry-to-db` 落地后的终点架构是：
`model_prices`（组行 → 默认行）经统一管线 L1-L5 出价，dual 双算清零后切换，legacy 保留
一个版本做回滚。本 change 处理切换之后的退役与收口。当前散落面（本提案实测）：

| 面 | 现状 |
| --- | --- |
| 数据 | 7 个价格落点：注册表 / 售价策略行 / 运行期文件 / 运维 alias 文件 / 8 个 Go 常量（`pricing_service.go:29-157`）/ 内嵌 catalog `fallback_pricing` / `price_cost` |
| 开关 | `pricing_pipeline`（设置→config→legacy 三级回落）、`model_pricing_source`、`model_registry_source` |
| 逻辑 | 解析链拆 8 文件 ~5500 行：`pricing_service.go` 1286、`billing_service.go` 1366、`channel_service.go` 1115、resolver+pipeline+registry 1132 |

## Goals / Non-Goals

- Goals: 生效层可观测；每层退役有数据闸门与回滚窗口；终态「注册表是唯一在售价格来源，
  代码内无第二份定价数据，解析链一处可读」；开关面收敛。
- Non-Goals: 不改任何在售价格；不动 L1-L5 语义与分组倍率；不动 `usage-billing-core`
  的结算行为（含 OpenAI 定价缺失零成本结算的既有 scenario）；不删除
  `modelcatalog.Catalog` 的身份/元数据读路径（`ui_presets` 等仍由文件+DB 装载）。

## Decisions

### D1: 可观测性先行，作为所有退役步骤的闸门

- Decision: 先做 resolution provenance 诊断端点 + coverage 审计，再动任何删除。
- 端点 `GET /api/v1/admin/pricing/resolution?model=&group_id=`：走一次与计费相同的
  `Resolve`，返回每层（registry / policy / file / static / catalog / fail-closed）的
  有无数据与胜出者。coverage 审计复用 dual 机制做 dry-run：列出删除 legacy 层后会
  改价、会 fail-closed、以及无默认行但在售的模型。
- Rationale: 三次事故（gpt-5.5、503、零成本）都源于「生效层不可见」。没有这层，后续
  每步删除都无法证明安全。
- Alternatives: 只靠 dual 日志——不够，日志只报差异，不报「哪层在生效」。

### D2: 静态常量层直接删除，不做数据化迁移

- Decision: `openAIGPT5x*` 常量、`matchOpenAIModel`、`matchByModelFamily`、
  `applyModelSpecificPricingPolicy` 残留整体删除；对应官方价已在迁移 216 种为注册表
  默认行，新模型价一律走注册表种子。
- Rationale: `move-model-registry-to-db` 已把 fallback 变成显式数据（`group_id IS NULL`）；
  把常量再迁一层是重复劳动。`update-openai-gpt55-fallback-pricing` 照常落地——它修的
  是退役前生效层的正确性，随后整层删除，其测试改造为断言注册表解析出相同值。
- Alternatives: 常量转 JSON 数据保留为「代码兜底」——否，保留两份数据就是保留漂移面。

### D3: 运行期文件层整体退役（含远程下载与热加载）

- Decision: 删除 `PricingService` 的文件装载/远程下载/热重载与 `pricing.fallback_file`；
  `unify-pricing-pipeline` 2.5 合并出的内建默认文档只服务于首次种子/测试 fixture，
  运行时取价不读文件。
- Rationale: 注册表 DB 是唯一运行期来源后，文件层只剩漂移风险（生产那份自撰 alias
  文件已是实证）。`add-remote-model-catalog-refresh` 的目录刷新属于身份/元数据面，
  不受影响。
- 注意：`PricingService` 上非定价职责（若有）迁出后再删包，tasks 里单列核查项。

### D4: 开关收敛为一个「定价来源」开关 + 注册表装载开关保留观察期

- Decision: soak 结束后，`pricing_pipeline` 与 `model_pricing_source` 合并为
  `pricing_source`（`legacy` 仅在迁移窗口内合法，之后端点对旧值返回 400）；
  `pricing.pipeline` config 键删除。`model_registry_source` 是身份装载开关，保留至
  dual 清零后一并评估——若 boot 迁移保证 DB 必在，则连开关一起删，仅保留文件为
  灾难回退装载源（无开关）。
- Rationale: 三个开关语义有重叠（都在回答「信谁」），但身份与价格是两个轴，硬合一个
  会把未切完的轴绑死；分两步收敛。

### D5: 与在途 change 的衔接

- `update-openai-gpt55-fallback-pricing`：先落地（当下正确性），其 spec 对
  `update-openai-gpt61-sol-catalog` 的修正保留；本 change 归档后其静态层任务自然失效。
- `unify-pricing-pipeline` 4.6 / 2.5 / 7.3 是 D2/D3/开关收敛的前置任务。
- `move-model-registry-to-db` 3.5（别名先于定价解析）完成后，
  `PricingService.buildModelLookupCandidates` 一族变体匹配才可删。

## Risks / Trade-offs

- 漏补默认行导致在售模型 fail-closed → coverage 审计清零是删除步骤的硬闸门；审计本身
  有单测（构造一个缺口模型，断言出现在清单里）。
- 删除 legacy 路径引入行为漂移 → 每步退役复用 `usage-billing-core` 行为保持 harness 的
  既有 fixture（价格字段逐项相等）；回滚 = 回退二进制（层删除不可开关回退，故 soak 窗口
  放在删除前而非删除后）。
- `usage-billing-core`「OpenAI 定价缺失零成本」scenario 与注册表 fail-closed 的交互：
  fail-closed 返回的仍是 `ErrModelPricingUnavailable` 信号，结算策略层行为不变；
  回归测试显式覆盖该组合。

## Migration Plan

1. Phase 1 诊断端点 + coverage 审计上线（纯增量，随时可回退）。
2. Phase 2 依审计补齐 `model_prices` 默认行（种子脚本生成，不手写）。
3. Phase 3 逐层退役：静态常量 → catalog `fallback_pricing` → 文件层；每步：
   dual dry-run 清零 → 合入 → 生产观察 ≥24h → 下一步。
4. Phase 4 soak 一个 release 后：合并开关、删除 legacy 解析链与 fixture。
5. Phase 5 spec 归档（`pricing-sources`、`model-catalog` MODIFIED）与文档同步。

每步独立可回退（回退 = 回退该步二进制/数据；数据操作均为幂等迁移）。

## Open Questions

- `model_registry_source` 开关最终删还是留（取决于 boot 迁移是否保证 DB 必在）——D4
  观察期后决定，不阻塞本 change 其它部分。
- 诊断端点是否需要历史快照（回看某天某模型的生效层）——首版只做实时，历史靠
  `usage_logs` 已记录的 provenance 字段（unify 6.1）。
