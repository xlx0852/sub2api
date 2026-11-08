## 1. 转发服务

- [x] 1.1 `GeminiGatewayService`：POST/GET `/v1beta/models/{model}:{action}`，`x-goog-api-key` 鉴权，`base_url` 可配
- [x] 1.2 流式（`streamGenerateContent`）与非流式（`generateContent`）双支持
- [x] 1.3 响应 usageMetadata → UsageTokens 映射（promptTokenCount / candidatesTokenCount / cachedContentTokenCount）
- [x] 1.4 上游错误原样透传（Google 错误格式）

## 2. 门禁放开

- [x] 2.1 入口 force-platform 检查：允许 gemini 平台（不再强制 antigravity）
- [x] 2.2 转发分支：gemini 平台走新服务，antigravity 走原 ForwardGemini
- [x] 2.3 恢复 `/v1beta` 路由（平台门控 gemini/antigravity）

## 3. 计费

- [x] 3.1 复用现有 token 计费路径（gemini-4-argon 已有定价行）
- [x] 3.2 单测：usage 映射、流式/非流式、错误透传

## 4. 验证

- [x] 4.1 go build + -tags unit 零新增回归
- [x] 4.2 真实上游（o10.top）端到端：generateContent 200 / streamGenerateContent SSE 正常 / GET /v1beta/models 透传 4 个模型
- [x] 4.3 部署验证 + 扣费核对（0.1.445，2026-11-08）：
  - 分组 51「Gemini o10」(gemini) + 账号 151「o10-Gemini」(apikey, base_url=o10.top)
  - 非流式：295 in / 9 out → input_cost 0.00059（295×2e-6）、output_cost 0.000108（9×12e-6），精确
  - 流式：SSE 帧原样透传，usage 旁路提取正常
  - 三处门禁全部放开：handler force-platform、转发分支、service 层 provisioning gate
  - OAuth/Code Assist 路径保持退役（仅 API Key 型可用）

## 5. 追加：模型清单端点（0.1.445）

- [x] 5.1 `GET /v1beta/models` gemini 平台改为透传上游（antigravity 保持静态列表）
- [x] 5.2 `GET /v1beta/models/{model}` 同上
