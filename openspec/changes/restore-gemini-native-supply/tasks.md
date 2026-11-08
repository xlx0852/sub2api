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
- [ ] 4.2 真实上游（o10.top）端到端
- [ ] 4.3 部署验证 + 扣费核对
