-- 246: 补齐兼容/国产模型家族的思考档位元数据。
--
-- 背景：244 沿用 240/241 的口径只覆盖了 OpenAI/Grok/Claude/DeepSeek/Kimi/GLM/Gemini，
-- 236/216 播种的 MiniMax、Qwen、MiMo、Muse、Nemotron、Mistral 以及若干 OpenCode
-- 兼容 ID 仍为空档位（后台显示「不支持思考」），而这些模型实际支持 reasoning/effort。
--
-- 口径（与 240/241/244 一致）：
--   * 档位来源：OpenCode Console / models.dev 的 reasoning_options（effort 列表）；
--     仅 toggle/budget 无 effort 列表的模型按注册表既有语义登记为固定档 high；
--   * DeepSeek V4.1 兼容变体沿用 241 的全量档位；gemini-pro-agent 沿用 gemini-3.1-pro；
--     其余固定档模型沿用 244 的 minimax-m3.1-flash 口径（[] + 'high'）；
--   * 只更新仍为空档位的行（supported='[]' 且 default=''），不覆盖运营手工配置；
--   * 不触碰明确非推理模型：embedding、图片/视频/音频、System One（decision/jev）、
--     grok-4.20-non-reasoning；
--   * is_reasoning 仅在本次有档位回填时置 true。
--
-- 幂等：重复执行 UPDATE 0；末尾校验缺失清单只剩明确非推理模型。

WITH cfg(id, levels, def) AS (
    VALUES
        -- DeepSeek 兼容变体（沿用 241 的 V4.1 全量档位）
        ('deepseek-v4-1-flash-1017-uncensored', '["none","minimal","low","medium","high","xhigh","max","ultra"]'::jsonb, 'high'),
        ('deepseek-v4.1-flash-1017-uncensored', '["none","minimal","low","medium","high","xhigh","max","ultra"]'::jsonb, 'high'),
        ('deepseek-v4.1-flash-abliterated',     '["none","minimal","low","medium","high","xhigh","max","ultra"]'::jsonb, 'high'),
        ('deepseek-v4.1-flash-abliterated-free','["none","minimal","low","medium","high","xhigh","max","ultra"]'::jsonb, 'high'),

        -- Gemini Pro Agent（沿用 gemini-3.1-pro）
        ('gemini-pro-agent',                    '["low","medium","high"]'::jsonb, 'medium'),

        -- MiniMax M 系列（Anthropic interleaved thinking；官方仅 toggle，固定 high）
        ('minimax-m2',                           '[]'::jsonb, 'high'),
        ('minimax-m2.1',                         '[]'::jsonb, 'high'),
        ('minimax-m2.5',                         '[]'::jsonb, 'high'),
        ('minimax-m2.7',                         '[]'::jsonb, 'high'),
        ('minimax-m2.7-highspeed',               '[]'::jsonb, 'high'),
        ('minimax-m3',                           '[]'::jsonb, 'high'),
        ('minimax-m3.1-flash',                   '["low","medium","high","xhigh","max"]'::jsonb, 'high'),

        -- Qwen（toggle/budget_tokens；3.8 起支持 effort）
        ('qwen3.5-plus',                         '[]'::jsonb, 'high'),
        ('qwen3.6-plus',                         '[]'::jsonb, 'high'),
        ('qwen3.7-max',                          '[]'::jsonb, 'high'),
        ('qwen3.8-flash',                        '["low","medium","xhigh"]'::jsonb, 'high'),
        ('qwen3.8-max',                          '["low","medium","xhigh"]'::jsonb, 'high'),
        ('qwen3.8-omni-flash',                   '["none","low","medium","xhigh"]'::jsonb, 'xhigh'),

        -- MiMo / Nemotron / Mistral（OpenCode 侧仅 toggle 的按固定 high）
        ('mimo-v2.5',                            '[]'::jsonb, 'high'),
        ('mimo-v2.5-pro',                        '[]'::jsonb, 'high'),
        ('mimo-v2.6-flash-free',                 '[]'::jsonb, 'high'),
        ('nemotron-3.5-lightning-free',          '[]'::jsonb, 'high'),
        ('nemotron-3.5-super-vl-free',           '["none","minimal","low","medium","high","xhigh"]'::jsonb, 'high'),
        ('mistral-large-4',                      '["none","high"]'::jsonb, 'high'),

        -- Muse（OpenCode Console / models.dev 明确 effort 阶梯）
        ('muse-ember-1.0',                       '["minimal","low","medium","high","xhigh","max"]'::jsonb, 'high'),
        ('muse-ember-1.1-free',                  '["minimal","low","medium","high","xhigh","max"]'::jsonb, 'high'),
        ('muse-spark-1.2',                       '["minimal","low","medium","high","xhigh"]'::jsonb, 'high'),
        ('muse-spark-1.3',                       '["minimal","low","medium","high","xhigh"]'::jsonb, 'high'),
        ('muse-wonder-1.0',                      '["minimal","low","medium","high","xhigh","max"]'::jsonb, 'high'),

        -- OpenCode 匿名/free 模型（models.dev 明确 effort 阶梯）
        ('amazon-ergo-1.0',                      '["low","medium","high","xhigh","max"]'::jsonb, 'high'),
        ('flint-v1.1-free',                      '[]'::jsonb, 'high'),
        ('hy4-flash-free',                       '["none","high"]'::jsonb, 'high'),
        ('iceman-free',                          '[]'::jsonb, 'high'),
        ('subq-savant-1.4-free',                 '["low","high","max"]'::jsonb, 'high'),
        ('tidepool-alpha-free',                  '["minimal","low","medium","high","xhigh","max"]'::jsonb, 'high')
)
UPDATE models m
SET supported_reasoning_levels = cfg.levels,
    default_reasoning_level = cfg.def,
    is_reasoning = TRUE,
    updated_at = NOW()
FROM cfg
WHERE m.id = cfg.id
  AND m.supported_reasoning_levels = '[]'::jsonb
  AND m.default_reasoning_level = ''
  AND m.enabled
  AND NOT m.retired;

-- 一致性断言：上述家族中仍有空档位的启用模型只允许是明确非推理/非 chat 条目。
DO $$
DECLARE
    bad int;
BEGIN
    SELECT count(*) INTO bad
    FROM models
    WHERE enabled AND NOT retired
      AND supported_reasoning_levels = '[]'::jsonb
      AND default_reasoning_level = ''
      AND (
            id LIKE 'minimax-m%'
         OR id LIKE 'qwen3.%'
         OR id LIKE 'mimo-v2.%'
         OR id LIKE 'muse-%'
         OR id LIKE 'nemotron-3.5-%'
         OR id LIKE 'mistral-large-%'
         OR id LIKE 'amazon-ergo-%'
         OR id LIKE 'flint-%'
         OR id LIKE 'hy4-%'
         OR id LIKE 'iceman-%'
         OR id LIKE 'subq-savant-%'
         OR id LIKE 'tidepool-%'
         OR id IN ('gemini-pro-agent')
      );
    IF bad > 0 THEN
        RAISE EXCEPTION '246 reasoning level backfill incomplete: % reasoning-capable compat models still have empty levels', bad;
    END IF;
END $$;
