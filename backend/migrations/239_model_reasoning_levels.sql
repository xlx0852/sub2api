-- 239: 模型注册表记录各模型支持的思考档位与默认档。
--
-- 目标：模型库(models) 维护每个模型的推理强度配置：
--   * supported_reasoning_levels：该模型支持的思考档位列表（JSON 字符串数组）；
--   * default_reasoning_level：默认档；客户端未指定推理强度时网关按它注入。
--
-- 语义约定（与后台模型注册页展示一致）：
--   * 列表非空 → 可选档位（例：["low","medium","high","xhigh","max"]）；
--   * 列表为空 + 默认档非空 → 固定档（例：固定档 · 默认 medium）；
--   * 列表为空 + 默认档为空 → 不支持思考 / 未配置。
-- 纯增量，幂等：ADD COLUMN IF NOT EXISTS / 条件 UPDATE。

ALTER TABLE models
    ADD COLUMN IF NOT EXISTS supported_reasoning_levels JSONB NOT NULL DEFAULT '[]'::JSONB,
    ADD COLUMN IF NOT EXISTS default_reasoning_level TEXT NOT NULL DEFAULT '';

-- 回填已知模型：gpt-6-astra 的档位来自 modelcatalog（low/medium/high/xhigh/max/ultra，默认 low）。
UPDATE models
SET supported_reasoning_levels = '["low","medium","high","xhigh","max","ultra"]'::jsonb,
    default_reasoning_level = 'low'
WHERE id = 'gpt-6-astra'
  AND supported_reasoning_levels = '[]'::jsonb
  AND default_reasoning_level = '';
