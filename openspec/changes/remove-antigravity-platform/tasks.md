## 1. 依赖测绘

- [x] 1.1 列出所有引用 antigravity 的非测试文件与符号
- [x] 1.2 区分「可整文件删除」与「需摘除分支的共享文件」
- [x] 1.3 识别 gemini 协议对 antigravity 转换层的依赖（确认可解耦）

## 2. 代码删除

- [x] 2.1 删除 `internal/pkg/antigravity/`（12 文件）
- [x] 2.2 删除 `internal/service/antigravity_*.go`（39 文件）与 `profit_antigravity_quota.go`
- [x] 2.3 摘除共享文件中的 antigravity 分支（调度、计费、限流、配额、路由、handler）
- [x] 2.4 移除平台常量 `PlatformAntigravity` 与错误透传/平台白名单条目
- [x] 2.5 移除 `/antigravity/*` 路由与 `GeminiV1BetaModels` 的 antigravity 分支
- [x] 2.6 移除 wire 依赖注入中的 antigravity 服务

## 3. 数据迁移

- [x] 3.1 迁移 222：删除 antigravity 分组（含 account_groups 关联）
- [x] 3.2 迁移 222：软删/清理残留 antigravity 账号（生产为 0）
- [x] 3.3 迁移 222：清理 model_prices / models 中的 antigravity 专属条目（如有）

## 4. 前端

- [x] 4.1 registry 移除 antigravity 平台条目
- [x] 4.2 平台徽章/图标保留历史值渲染（旧数据不报错）
- [x] 4.3 保留 antigravity 表单区块与 i18n（历史数据渲染兼容），仅从创建器隐藏

## 5. 验证

- [x] 5.1 go build ./... 通过
- [x] 5.2 -tags unit 套件零新增回归
- [x] 5.3 vue-tsc + vite build 通过
- [x] 5.4 部署验证（0.1.449，2026-11-08）：
  - /antigravity/v1/messages、/antigravity/models、/antigravity/v1beta/models 全部 404
  - 迁移 222 执行：antigravity 分组删除、9 个模型退役、0 残留账号
  - gemini /v1beta generateContent 仍正常（200，返回标准 Gemini 响应）
  - 启动日志无 ERROR/panic
