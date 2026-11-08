## ADDED Requirements

### Requirement: Gemini native protocol SHALL be served for the gemini platform

平台 `gemini` SHALL 通过 `/v1beta/models/{model}:{action}` 承载 Gemini 原生协议（`generateContent` / `streamGenerateContent`），
使用 `x-goog-api-key` 鉴权，并支持账号级 `base_url` 覆盖以接入第三方 Gemini 兼容上游。

#### Scenario: Non-streaming generateContent

- **WHEN** 客户端向 `/v1beta/models/gemini-4-argon:generateContent` 发送标准 Gemini 请求体
- **THEN** 网关转发到账号配置的上游并原样返回 `candidates` / `usageMetadata`

#### Scenario: Antigravity path unchanged

- **WHEN** 请求来自 antigravity 平台分组
- **THEN** 仍走 `AntigravityGatewayService.ForwardGemini`，行为与恢复前一致

### Requirement: Gemini usage SHALL map to the shared token billing

Gemini 响应的 `usageMetadata` SHALL 映射到统一 UsageTokens（prompt → input，candidates → output，cachedContent → cache read）后走现有 token 计费。

#### Scenario: Billing from usageMetadata

- **WHEN** 上游返回 `{"usageMetadata":{"promptTokenCount":295,"candidatesTokenCount":9}}`
- **THEN** usage 日志记录 input=295 / output=9，并按该模型的注册表定价行计费
