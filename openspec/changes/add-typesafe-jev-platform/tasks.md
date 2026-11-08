## 1. 平台与模型注册

- [x] 1.1 `domain.PlatformTypesafe = "typesafe"` + service 别名；加入错误透传平台列表
- [x] 1.2 分组/账号 handler 的平台 oneof 白名单加 `typesafe`
- [x] 1.3 迁移 221：`models` 表种子（jev-1.13.0 / jev-1.14.0 / jev-latest 别名）
- [x] 1.4 迁移 221：`model_prices` 默认行（USD, manual, input=4.2e-8/token, output=0）

## 2. 上游客户端

- [x] 2.1 `TypesafeGatewayService`：构造上游请求（Bearer auth、JSON body、透传两个 Danger-Zone header）
- [x] 2.2 账号解析：`credentials.base_url`（默认 `https://api.typesafe.ai`）+ `api_key`
- [x] 2.3 上游错误映射（400/422/429 → 本地错误；429 透传 retry-after）

## 3. 入站 handler

- [x] 3.1 `POST /v1/systemone` 路由（apiKeyAuth + requireGroup + 平台分支）
- [x] 3.2 请求体最小校验（model 非空、questions 非空）后原样透传
- [x] 3.3 响应体原样返回，提取 `usage.input_tokens` / `usage.output_tokens` 供计费
- [x] 3.4 `GET /v1/models` typesafe 分支返回注册表里的 jev 模型

## 4. 计费

- [x] 4.1 计费路径：input_tokens 计价、output_tokens 记 0（复用 CalculateCostUnified，pricing 行 output=0）
- [x] 4.2 usage_logs 落库：model、input/output tokens、total_cost
- [x] 4.3 单测：$42/Btok 换算、output 免费、未知模型 fail-closed

## 5. 验证

- [x] 5.1 go build ./... + -tags unit 零新增回归
- [ ] 5.2 真实上游连通性测试（**阻塞：需 TypeSafe API key**）
- [ ] 5.3 部署验证：/v1/systemone 端到端 + 扣费单价核对（待 5.2 提供凭据）

## 6. 第三方兼容网关（2026-11-08 追加）

- [x] 6.1 `base_url` 可配（默认 https://api.typesafe.ai）
- [x] 6.2 `systemone_path` 可配（默认 /v1/systemone；第三方如 api.b.ai 用 /v1/decisions）
- [x] 6.3 `models_path` 可配（默认 /v1/models）
- [x] 6.4 路径自动补前导斜杠，避免拼出 hostv1/xxx
- [x] 6.5 单测锁定：路径/鉴权/请求体原样透传/Danger-Zone 头/上游错误透传/缺 key 报错
- [x] 6.6 实测 api.b.ai：/v1/decisions 返回标准 System One 结构，usage 字段名一致，Bearer 鉴权一致
