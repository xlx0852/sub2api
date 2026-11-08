## ADDED Requirements

### Requirement: TypeSafe Jev SHALL be served on its native System One protocol

平台 `typesafe` SHALL 通过专用端点 `POST /v1/systemone` 承载 Jev，请求与响应体 SHALL 与 TypeSafe 官方 OpenAPI（`https://api.typesafe.ai/openapi.json`）一致，不得转换为 chat/messages 语义。

#### Scenario: Noul question round-trip

- **WHEN** 客户端向 `/v1/systemone` 发送 `{"model":"jev-1.13.0","state":"...","questions":{"q":{"type":"noul","instructions":"..."}}}`
- **THEN** 网关透传到 `https://api.typesafe.ai/v1/systemone` 并原样返回 `{"model","answers":{"q":{"type":"noul","noul":0.98}},"usage":{...}}`

#### Scenario: Unsupported question type for model version

- **WHEN** 请求 `jev-1.13.0` 携带 `type:"box"` 问题
- **THEN** 上游 422 原样透传，网关不静默降级

### Requirement: Jev billing SHALL charge input tokens only

Jev 计费 SHALL 只对 `usage.input_tokens` 计价（$42/Btok = 4.2e-8 USD/token），`usage.output_tokens` SHALL 记入 usage 日志但不产生费用。

#### Scenario: Output tokens are free

- **WHEN** 上游返回 `{"input_tokens":1000,"output_tokens":500}`
- **THEN** `total_cost` 等于 `1000 × 4.2e-8`，output 部分为 0

#### Scenario: Unknown model fails closed

- **WHEN** 请求的 model 在 `model_prices` 中无定价行
- **THEN** 请求以 fail-closed 处理，不按 0 元计费
