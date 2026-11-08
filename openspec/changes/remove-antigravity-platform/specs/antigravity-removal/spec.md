## ADDED Requirements

### Requirement: The Antigravity platform SHALL be removed

平台 `antigravity` SHALL 从代码与数据中彻底移除：不再有平台常量、账号/分组类型、路由端点或专属服务实现。

#### Scenario: Antigravity endpoints are gone

- **WHEN** 客户端请求 `/antigravity/v1beta/models/{model}:generateContent`
- **THEN** 返回 404，不再有 antigravity 转换层处理

#### Scenario: Antigravity cannot be provisioned

- **WHEN** 管理员尝试创建 platform=antigravity 的分组或账号
- **THEN** 请求被拒绝（平台不在白名单）

### Requirement: Gemini native supply SHALL remain unaffected

移除 antigravity 后，`gemini` 平台的 `/v1beta` 原生协议供给 SHALL 继续正常工作。

#### Scenario: Gemini generateContent still works

- **WHEN** 客户端向 `/v1beta/models/gemini-4-argon:generateContent` 发送请求
- **THEN** 网关仍转发到 gemini 平台账号并返回标准 Gemini 响应
