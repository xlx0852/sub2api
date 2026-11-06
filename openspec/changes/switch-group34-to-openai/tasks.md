## 1. Pre-flight probing

- [x] 1.1 Probe `/v1/models` on all three upstreams — all 200 with OpenAI-shaped payloads.
- [x] 1.2 Probe `/v1/chat/completions` non-stream — `hk-api` 200; `opencode.ai/zen/go` 200 once
      `x-opencode-session` is present (the gateway injects it by host).
- [x] 1.3 Probe streaming and `/v1/messages` on `hk-api` — both work; the upstream is a
      full-protocol gateway.
- [x] 1.4 Record traffic exposure before touching anything: group 34 has 18 active API keys;
      its `/v1/messages` traffic had already fallen to 3 requests on the switch day.

## 2. Execution

- [x] 2.1 Back up account rows (platform/extra/mapping) and the group row to
      `/opt/sub2api/backups/platform-change-20261106160615/`.
- [x] 2.2 Flip `accounts 81,139,142` and `groups 34` to `openai` in one transaction.

## 3. Verification

- [x] 3.1 `/v1/chat/completions`: k3, glm-5.3, qwen3.8-max, deepseek-v4.1-flash all 200.
- [x] 3.2 Streaming: k3 and glm-5.3 produce chunks and terminate with `[DONE]`.
- [x] 3.3 All three account tests succeed (after the probe-default-model fix in 0.1.424).
- [x] 3.4 `/v1/messages` returns 403 naming the platform mismatch.

## 4. Follow-up fixes

- [x] 4.1 Account test defaults to the account's own first mapped model instead of catalog
      `gpt-5.5` (0.1.424).
- [x] 4.2 Account 142 mapping pruned from 35 to 17 entries (18 models no longer served by the
      upstream); backup kept alongside the platform-change backup.
