-- 252: 补齐模型注册表的能力画像字段。
--
-- 背景：251 只新增了 max_output_tokens / input_types / 三个能力布尔列，并只回填了少量模型；
-- 线上 105 个模型里仍有大量字段为空或停留在默认值，模型注册页无法反映真实能力。
--
-- 数据来源与优先级：
--   1. models.dev 官方 provider 规格（输出上限、输入模态、结构化输出）；
--   2. 仓库内 model_prices_and_context_window.json 的显式字段（补输出、输入、结构化、联网、系统消息）；
--   3. 仓库既有迁移/catalog 已登记的同族规格（Gemini 4 等级变体、gpt-6、swe-2、Jev）。
--
-- 写入语义（保守、幂等）：
--   * max_output_tokens 仅在 NULL 时回填，不覆盖运营手工值；
--   * input_types 与现有值取并集（text 始终保留，顺序固定 text/image/video/pdf），不删除已有类型；
--   * supports_structured_outputs / supports_web_search 只补 TRUE，不把已知值改成 FALSE；
--   * supports_system_messages 仅在来源明确为 FALSE 时收紧，其他情况保留现有值；
--   * 无法确认的字段保持原值，不猜测。

WITH meta(id, max_output_tokens, input_types, structured, web, sys) AS (
    VALUES

        ('amazon-ergo-1.0', 131072, '["text"]'::jsonb, NULL, NULL, NULL),
        ('claude-fable-5', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('claude-fable-5-1', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('claude-fable-5-2', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('claude-haiku-5-5', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('claude-opus-4-5-20251101', 64000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('claude-opus-4-6', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('claude-opus-4-7', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('claude-opus-4-8', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('claude-opus-5', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('claude-opus-5-5', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('claude-sonnet-4', 64000, '["text","image","pdf"]'::jsonb, NULL, NULL, NULL),
        ('claude-sonnet-4-6', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('claude-sonnet-5', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('claude-sonnet-5-5', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('codex-auto-review', 128000, '["text","image"]'::jsonb, TRUE, TRUE, TRUE),
        ('deepseek-flash', 393216, '["text","image"]'::jsonb, TRUE, NULL, TRUE),
        ('deepseek-v4-1-flash-1017-uncensored', 384000, '["text","image"]'::jsonb, TRUE, NULL, TRUE),
        ('deepseek-v4-flash', 393216, '["text","image"]'::jsonb, TRUE, NULL, TRUE),
        ('deepseek-v4-pro', 393216, '["text"]'::jsonb, TRUE, NULL, TRUE),
        ('deepseek-v4.1-flash', 384000, '["text","image"]'::jsonb, TRUE, NULL, TRUE),
        ('deepseek-v4.1-flash-1017', 384000, '["text","image"]'::jsonb, TRUE, NULL, TRUE),
        ('deepseek-v4.1-flash-fast', 384000, '["text","image"]'::jsonb, TRUE, NULL, NULL),
        ('deepseek-v4.1-flash-ultra-fast', 384000, '["text","image"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-carbon', 32768, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-carbon-high', 32768, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-carbon-low', 32768, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-carbon-medium', 32768, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-hydrogen', 65536, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-hydrogen-high', 65536, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-hydrogen-low', 65536, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-hydrogen-medium', 65536, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-hydrogen-sonar', 65536, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-hydrogen-tiered-high', 65536, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-hydrogen-tiered-xhigh', 65536, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-hydrogen-xhigh', 65536, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-neon', 65536, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-neon-high', 65536, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-neon-low', 65536, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-neon-medium', 65536, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gemini-4-neon-xhigh', 65536, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('glm-5.1', 131072, '["text"]'::jsonb, TRUE, NULL, NULL),
        ('glm-5.2', 131072, '["text"]'::jsonb, TRUE, NULL, NULL),
        ('glm-5.3', 131072, '["text"]'::jsonb, TRUE, NULL, NULL),
        ('glm-5.3-abliterated', NULL, '["text"]'::jsonb, NULL, NULL, NULL),
        ('glm-5.3-flash', 131072, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('glm-5.3-flash-abliterated', NULL, '["text"]'::jsonb, NULL, NULL, NULL),
        ('glm-5.3-flashx', 131072, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('glm-5.4', 131072, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gpt-5.2', 128000, '["text","image"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-5.3-codex', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, FALSE),
        ('gpt-5.4', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, TRUE),
        ('gpt-5.4-mini', 128000, '["text","image"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-5.4-nano', 128000, '["text","image"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-5.5', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-5.5-cyber', 128000, '["text","image"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-5.5-pro', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-5.6', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gpt-5.6-cyber', 128000, '["text","image"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-5.6-luna', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-5.6-sol', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-5.6-terra', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-6', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-6-astra', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-6-luna', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-6-sol', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-6.1-sol', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-6.1-terra', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-6.2-astra', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-6.2-sol', 128000, '["text","image","pdf"]'::jsonb, TRUE, TRUE, TRUE),
        ('gpt-6.3-astra', 128000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('gpt-image-2', NULL, '["text","image"]'::jsonb, NULL, NULL, NULL),
        ('grok-4.20-0309-reasoning', 30000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('grok-4.20-multi-agent-0309', 30000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('grok-4.20-non-reasoning', 30000, '["text","image"]'::jsonb, TRUE, NULL, NULL),
        ('grok-4.20-reasoning', 30000, '["text","image"]'::jsonb, TRUE, NULL, NULL),
        ('grok-4.3', 30000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('grok-4.5', 500000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('grok-4.6', 500000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('grok-4.7', 500000, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('hy4-flash-free', 65536, '["text","image"]'::jsonb, NULL, NULL, NULL),
        ('jev-1.13.0', NULL, '["text","image"]'::jsonb, NULL, NULL, NULL),
        ('jev-1.14.0', NULL, '["text","image"]'::jsonb, NULL, NULL, NULL),
        ('k3', 1048576, '["text","image","video"]'::jsonb, TRUE, NULL, NULL),
        ('k3-256k', 262144, '["text","image"]'::jsonb, TRUE, NULL, NULL),
        ('kimi-for-coding', 32768, '["text","image","video"]'::jsonb, NULL, NULL, NULL),
        ('kimi-for-coding-highspeed', 32768, '["text","image","video"]'::jsonb, TRUE, NULL, NULL),
        ('kimi-k2', 262144, '["text"]'::jsonb, NULL, NULL, NULL),
        ('kimi-k2-thinking', 262144, '["text"]'::jsonb, NULL, NULL, NULL),
        ('kimi-k2.5', 65536, '["text","image","video"]'::jsonb, NULL, NULL, NULL),
        ('kimi-k2.6', 262144, '["text","image","video"]'::jsonb, TRUE, NULL, NULL),
        ('kimi-k3', 1048576, '["text","image","video"]'::jsonb, TRUE, NULL, NULL),
        ('kimi-k3.1-pro', 1048576, '["text","image","video"]'::jsonb, TRUE, NULL, NULL),
        ('minimax-m3.1-flash', 524288, '["text","image","video"]'::jsonb, TRUE, NULL, NULL),
        ('muse-ember-1.0', 524288, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('muse-ember-1.1-free', 270000, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('muse-spark-1.2', 131072, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('muse-spark-1.3', 131072, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('muse-wonder-1.0', 131072, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('qwen3.8-flash', 131072, '["text","image","video"]'::jsonb, TRUE, NULL, NULL),
        ('qwen3.8-max', 131072, '["text","image","video","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('qwen3.8-omni-flash', 131072, '["text","image","video"]'::jsonb, TRUE, NULL, NULL),
        ('subq-savant-1.4-free', 4194304, '["text","image","pdf"]'::jsonb, TRUE, NULL, NULL),
        ('swe-2', NULL, '["text"]'::jsonb, NULL, NULL, NULL),
        ('tidepool-alpha-free', 131072, '["text"]'::jsonb, NULL, NULL, NULL)
),
merged AS (
    SELECT
        m.id,
        COALESCE(m.max_output_tokens, meta.max_output_tokens) AS max_output_tokens,
        (
            SELECT jsonb_agg(v.t ORDER BY v.ord)
            FROM (VALUES ('text', 1), ('image', 2), ('video', 3), ('pdf', 4)) AS v(t, ord)
            WHERE (m.input_types ? v.t) OR (meta.input_types ? v.t)
        ) AS input_types,
        m.supports_structured_outputs OR COALESCE(meta.structured, FALSE) AS structured,
        m.supports_web_search OR COALESCE(meta.web, FALSE) AS web,
        CASE
            WHEN meta.sys IS NULL THEN m.supports_system_messages
            ELSE m.supports_system_messages AND meta.sys
        END AS sys
    FROM models m
    JOIN meta ON meta.id = m.id
)
UPDATE models m
SET max_output_tokens = merged.max_output_tokens,
    input_types = merged.input_types,
    supports_structured_outputs = merged.structured,
    supports_web_search = merged.web,
    supports_system_messages = merged.sys,
    updated_at = NOW()
FROM merged
WHERE m.id = merged.id
  AND (
        m.max_output_tokens IS DISTINCT FROM merged.max_output_tokens
     OR m.input_types IS DISTINCT FROM merged.input_types
     OR m.supports_structured_outputs IS DISTINCT FROM merged.structured
     OR m.supports_web_search IS DISTINCT FROM merged.web
     OR m.supports_system_messages IS DISTINCT FROM merged.sys
  );

-- 一致性断言：所有模型都必须有至少包含 text 的输入类型数组。
DO $$
DECLARE
    bad int;
BEGIN
    SELECT count(*) INTO bad
    FROM models
    WHERE jsonb_typeof(input_types) <> 'array'
       OR NOT (input_types ? 'text')
       OR jsonb_array_length(input_types) = 0;
    IF bad > 0 THEN
        RAISE EXCEPTION '252 model profile backfill incomplete: % models have invalid input_types', bad;
    END IF;
END $$;
