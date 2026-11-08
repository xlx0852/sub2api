# restore-gemini-native-supply

## Why

0.1.272 下线了 Gemini 原生供给面（`/v1beta/models/*:generateContent` 路由 + gemini 平台账号），只保留 antigravity 转换层。现在需要接入第三方 Gemini 兼容上游（如 o10.top，实测同时支持 `/v1beta` 原生协议与 OpenAI 兼容协议），必须恢复 gemini 平台的原生转发能力。

当前代码状态（实测确认）：
- `GeminiV1BetaModels` handler 仍完整（747 行，含会话粘性、thoughtSignature 清理、failover）
- 但有两处硬门禁把非 antigravity 平台一律 410：入口的 force-platform 检查、转发分支的 `else` 分支
- 独立的 Gemini 转发服务已删除，只剩 `AntigravityGatewayService.ForwardGemini`（会把请求改写成 antigravity 格式，不适用于标准 Gemini 上游）

## What Changes

- 新增 `GeminiGatewayService`：标准 Gemini 原生协议转发（`/v1beta/models/{model}:{action}`，`x-goog-api-key` 鉴权）
- 放开两处 410 门禁：允许 `gemini` 平台走原生转发分支，antigravity 行为不变
- 恢复 `/v1beta` 路由（平台门控：仅 gemini / antigravity）
- 支持账号级 `base_url` 覆盖（第三方 Gemini 兼容上游）
- 计费：复用现有 token 计费（usageMetadata → UsageTokens 映射）

## Impact

- Affected specs: 新增 `gemini-native`；修改 `account-selection`（gemini 平台可调度）
- Affected code: `internal/service/gemini_gateway_service.go`（新）、`internal/handler/gemini_v1beta_handler.go`、`internal/server/routes/gateway.go`
- 不改 antigravity 路径行为
- 不恢复批量生图子系统（独立轮次）
