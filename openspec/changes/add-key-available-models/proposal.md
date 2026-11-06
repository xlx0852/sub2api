# Change: Show each API key the models it can actually call

## Why

用户在 API Keys 页只能看到 Key 绑定的「分组名」，无法知道这个 Key 到底能调哪些模型。
唯一的途径是记住分组规则或自己试错：分组由账号 `model_mapping` 决定，还可能被分组的
自定义模型清单覆盖（`ModelsListConfig`），OpenAI 分组还会并入目录默认模型。结果是用户
建错 Key、或拿到 404 `model_not_found` 才发现该模型不在自己分组里。

同时，同一天上线的模型注册表页（`/admin/models`）是纯桌面布局：主表格、两个诊断表格
与编辑器表单在 375px 下只能横向滚动，管理员无法在手机上完成排查。

## What Changes

- 新增用户侧端点 `GET /api/v1/keys/:id/models`，返回该 Key 的可用模型、平台与分组。
- **解析逻辑唯一化**：把原先散在 gateway handler 的合并/过滤函数搬进
  `service/group_available_models.go`，`/v1/models` 与新端点共用
  `ResolveGroupAvailableModels` + `ResolveGroupCustomModelsList`。面板显示的清单与客户端
  实际拿到的清单因此不会漂移。
- Keys 页新增「可用模型」列：按 Key 懒加载、仅列可见时请求、前 6 个展示并可展开。
- 模型注册表页补齐移动端：主列表、诊断逐层视图、coverage 审计结果在窄屏改为卡片/堆叠
  布局，筛选控件与创建按钮全宽，编辑器表单从单列起排。
- **清单口径修正（营运实测反馈）**：组内账号全部有显式 `model_mapping` 时，清单只等于映射
  并集，不再并入平台 catalog（此前「国模abliterated」组映射 8 个模型却列出 23 个，多出的
  gpt-5.x/6.x/swe-* 在该组根本调不通）。并入 catalog 只保留给「组内存在无 mapping 账号」
  的组——那种账号对全部模型放行。分组自定义清单启用时，运营显式勾选的平台内置模型仍然
  放行（人工裁决优先，便于模型先上架后补 mapping）。
- `openapi/control-plane.yaml` 增加该端点（前端客户端由生成器产出）。

## Impact

- Specs: 新增 `key-model-visibility` 能力。
- Code: `service/group_available_models.go`（新）、`handler/api_key_handler.go`、
  `handler/gateway_handler.go`（删除重复辅助函数）、`routes/user.go`、
  `KeysView.vue`、`ModelsView.vue`、i18n（zh/en）、control-plane 契约与生成客户端。
- 行为影响：`/v1/models` 输出不变（重构为等价实现，已用同一 Key 实测两侧结果逐项相同）。
- 管理员仍无「模拟某用户视角」的能力；本 change 只暴露 Key 自己的清单。

## Approval Gate

后端端点与前端展示已按用户明确要求实现并上线（0.1.419 / 0.1.420）。本 proposal 用于补齐
规格记录；后续若要改口径（例如 OpenAI 分组不再并入目录默认集）需另开 change，因为那会
同时改变客户端 `/v1/models` 的返回。
