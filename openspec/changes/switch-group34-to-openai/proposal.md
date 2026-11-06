# Change: Switch group 34 to the OpenAI-compatible platform

## Why

组 34「国模集合」的三个上游（`hk-api.x5m5x.com`、`opencode.ai/zen/go` ×2）实际都是
**全协议网关**，同一把 key 同时提供 `/v1/chat/completions`、`/v1/responses` 和
`/v1/messages`。原先账号与分组都挂在 anthropic 平台，只能走 `/v1/messages`，等于把一个
OpenAI 兼容上游当成 Anthropic 上游用。

实测（2026-11-06）：

| 上游 | `/v1/chat/completions` | 流式 | `/v1/messages` | `/v1/responses` |
|---|---|---|---|---|
| hk-api.x5m5x.com | 200 | 4 chunks + [DONE] | 200 | 200 |
| opencode.ai/zen/go | 200（需 `x-opencode-session`，网关按 host 自动注入） | ✓ | 同样 200 | — |

改用 OpenAI 兼容入口后，上游能力与网关路径一致，减少一层协议形态差异。

## What Changes

- 账号 81 / 139 / 142 与分组 34 的 platform 从 `anthropic` 改为 `openai`（同一事务）。
- 组 34 的入口从 `/v1/messages` 变为 `/v1/chat/completions`（及 `/v1/responses`）；
  `/v1/messages` 对该组返回 403 并提示「use an Anthropic group」。
- **破坏性变更**：任何仍向该组发送 Anthropic 协议的客户端会立即失败。

## Impact

- Specs: 无（这是运营侧的平台归属调整，不新增能力契约）。
- 影响面：组 34 有 18 个活跃 API key。
- 迁移依据：该组 `/v1/messages` 流量在切换前已自然降至近零（11-02 为 839 次/日，
  11-06 仅 3 次且最后一次在 09:09），切换时刻实际在用的客户端已在 OpenAI 路径上。

## Rollback

```sql
BEGIN;
UPDATE accounts SET platform='anthropic' WHERE id IN (81,139,142);
UPDATE groups   SET platform='anthropic' WHERE id=34;
COMMIT;
```

改前的完整状态备份在 `/opt/sub2api/backups/platform-change-20261106160615/`。

## Verification（2026-11-06 16:06）

- `/v1/chat/completions`：k3 / glm-5.3 / qwen3.8-max / deepseek-v4.1-flash 全部 200。
- 流式：k3 与 glm-5.3 均正常分片并以 `[DONE]` 结束。
- 三个账号测试（不指定模型）全部 success。
- `/v1/messages` 返回 403，错误信息明确指向 Anthropic 组。

## Follow-up

- 账号测试默认模型原先固定用 catalog 的 `gpt-5.5`，对只映射自有模型的第三方账号必然
  `model_not_found`。已改为「优先取账号 mapping 的第一个模型」（0.1.424）。
- 账号 142 的 mapping 有 18 个模型上游已下架（`deepseek-flash`、`glm-5`、`mimo-v2.5` 等），
  已清理并按 17 个真实可用模型重建；备份见 `/opt/sub2api/backups/account142-mapping-*.json`。
