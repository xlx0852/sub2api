## 1. Implementation

- [x] 1.1 `service.ResolveGroupAvailableModels` / `ResolveGroupCustomModelsList` / `DefaultModelIDsForPlatform` / `filterModelsByCustomList`：唯一解析入口（从 gateway handler 搬入）。
- [x] 1.2 `/v1/models` 改调 1.1，并删除 handler 内重复的 6 个辅助函数；行为等价。
- [x] 1.3 `GET /api/v1/keys/:id/models`（归属校验、无分组返回空列表、未注入 gateway 时返回空而非报错）。
- [x] 1.4 `openapi/control-plane.yaml` 增端点；`pnpm generate:api` 产出客户端。
- [x] 1.5 Keys 页「可用模型」列：懒加载、列可见时才请求、前 6 个 + 展开/收起、zh/en 文案。
- [x] 1.6 模型注册表页移动端：主列表卡片、诊断逐层堆叠、coverage 审计卡片、筛选与表单响应式。
- [x] 1.7 `KeysView.spec` 补 `getAvailableModels` mock 与列顺序断言（5/5 通过）。

## 2. Verification

- [x] 2.1 同一 Key（组 49）实测：`/v1/models` 与 `/keys/:id/models` 均返回 23 个模型且顺序相同。
- [x] 2.2 端点鉴权：未带凭据 401；跨用户访问返回 not found。
- [x] 2.3 `go build ./...`、`vue-tsc`、`vite build` 通过。
- [x] 2.4 vitest：`KeysView.spec` 5/5；全量回到既有基线（3 文件 22 个既有失败，已用 stash 对照父提交确认）。
- [ ] 2.5 **真机/窄屏视觉复核未完成**：验证环境无法设置浏览器视口宽度、也没有用户登录会话，因此未截图确认 `/admin/models` 与 `/keys` 的 375px 渲染。需要人工按 proposal 的断点检查一遍。

## 3. Deploy log

- 2026-11-06 0.1.419（`71d0a5007`）：后端 `GET /keys/:id/models` + Keys 页可用模型列。
- 2026-11-06 0.1.420（`0807ba60b`）：模型注册表页与可用模型列的移动端布局；后端仅版本对齐
  （自 0.1.419 起无代码变更）。前端 `current → 0.1.420-mobile`，`rollback → 0.1.419-keymodels`。

## 4. Model list truthfulness fix

- [x] 4.1 `GetAvailableModels` 返回 `allowAll`（组内存在无 mapping 账号），缓存改为带语义的 entry。
- [x] 4.2 `ResolveGroupAvailableModels` 只在 `allowAll` 时并入 OpenAI catalog。
- [x] 4.3 `ResolveGroupCustomModelsList`：启用清单时把平台内置模型并入 source，让运营勾选生效。
- [x] 4.4 更新 3 个断言「无条件并入 catalog」的既有测试；把已从 catalog 移除的 `gpt-5.4` 期望换成 `gpt-5.6-terra`。
- [x] 4.5 新增单测：显式 mapping 不掺 catalog / 启用清单放行 catalog 模型 / 未启用清单原样返回。
- [x] 4.6 线上数据修正：账号 149 的 mapping 清掉上游自映射条目（`zai-glm-5-3`、`deepseek-v4-1-flash-1017`），只留标准 ID → 上游 ID。
- [x] 4.7 部署 0.1.422 后实测：组 49 的 `/v1/models` 与 `/keys/:id/models` **均为 8 个**且完全一致；真实请求 200。
