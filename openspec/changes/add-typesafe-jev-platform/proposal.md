# add-typesafe-jev-platform

## Why

TypeSafe AI 的 Jev 是一个**协议形态完全不同**的模型：不是 chat completions / messages / responses，而是 `POST /v1/systemone`——发送 `state`（共享上下文）+ 命名 `questions`（类型化问题集），返回结构化答案（概率 / 选项 / 分数 / 边界框），无文本生成、无 messages 数组、无流式、无 tool calling。

现有转发管道（OpenAI/Anthropic/Gemini 兼容层）无法承载它：请求体结构不同、响应体结构不同、计费口径不同（**只按 input token 计费，output token 免费**，$42/Btok）。

## What Changes

- 新增 `platform = "typesafe"`（账号、分组、模型注册表、错误透传规则、配额平台）
- 新增专用入站端点 `POST /v1/systemone`（透传到 `https://api.typesafe.ai/v1/systemone`），以及 `GET /v1/models` 的 typesafe 分支
- 新增 `TypesafeGatewayHandler` + `TypesafeGatewayService`（独立于现有 gateway 管道，避免污染 chat 语义）
- 计费：`billing_mode = token`，但**只有 input token 计价**；output token 计入 usage 日志但不计价
- 定价行：`jev-1.13.0` / `jev-1.14.0` / 别名 `jev-latest`，$42/Btok = $0.042/Mtok = 4.2e-8 per token（USD）
- 模型注册表种子：`models` / `model_prices` / `model_aliases`
- 透传两个 TypeSafe 专属 header：`TypeSafe-Danger-Zone-Long-Context`、`TypeSafe-Danger-Zone-Images`

## Impact

- Affected specs: 新增 `typesafe-jev`；修改 `account-selection`（新平台可调度）、`model-catalog`（新模型）
- Affected code: `internal/domain/constants.go`、`internal/handler/typesafe_gateway_handler.go`（新）、`internal/service/typesafe_gateway_service.go`（新）、`internal/server/routes/gateway.go`、`internal/handler/admin/group_handler.go`、`internal/model/error_passthrough_rule.go`、`migrations/221_seed_typesafe_jev.sql`（新）
- 不改动现有 chat/responses/messages 管道
- 首个版本只支持非流式（TypeSafe 无 stream 语义）；图片/Box 需 `TypeSafe-Danger-Zone-Images` 头，且官方标注为 preview（可配置开关）
