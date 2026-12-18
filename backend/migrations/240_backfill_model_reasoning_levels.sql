-- 240: 回填常见模型的支持思考档位与默认档（幂等）。
--
-- 239 只回填了 gpt-6-astra。本迁移按仓库内已有的权威依据补齐线上常用模型：
--   * OpenAI/Grok：frontend UseKeyModal(opencode.json) 的 variants 档位 + 网关
--     openAIModelSupportsMaxReasoningEffort/normalizeOpenAIReasoningEffortForModel 规则；
--   * Claude/Anthropic：Mirasim relay / Anthropic output_config.effort 阶梯
--     （low/medium/high/xhigh/max，GPT-5.4+ 家族），以及模型定价能力标记
--     supports_max/xhigh_reasoning_effort；
--   * DeepSeek / Kimi / GLM：网关 GLMDeepSeekV4ReasoningEffort + Mirasim
--     mirasimModelAcceptsEffort（low/high/max；DeepSeek 另接受 off 但不写入默认键）；
--   * Gemini / Antigravity：thinkingLevel 档位（low/medium/high/xhigh）。
--
-- 只更新仍为空（supported='[]' 且 default=''）的行，不覆盖运营已手工维护的配置。
-- 默认档选择与各模型族默认行为一致：OpenAI/GPT 用 low 或 medium（沿用官方客户端
-- variants 的主档位；gpt-6-astra 保持 239 回填的 low），Claude 用 medium，其余用 high
-- 或与模型族一致的最低默认档。

WITH cfg(id, levels, def) AS (
    VALUES
        -- OpenAI GPT-6 / GPT-5.6 / GPT-5.5 / Codex 家族（与 opencode.json variants 对齐）
        ('gpt-6-astra',        '["low","medium","high","xhigh","max","ultra"]'::jsonb, 'low'),
        ('gpt-6.2-astra',      '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('gpt-6.2-sol',        '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('gpt-6.1-terra',      '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('gpt-6.1-sol',        '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('gpt-6.3-astra',      '["low","medium","high","xhigh","max"]'::jsonb,         'high'),
        ('gpt-6-sol',          '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('gpt-6-luna',         '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('gpt-6',              '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('gpt-5.6',            '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('gpt-5.6-sol',        '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('gpt-5.6-terra',      '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('gpt-5.6-luna',       '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('gpt-5.5',            '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('gpt-5.5-pro',        '["medium","high","xhigh","max"]'::jsonb,               'high'),
        ('gpt-5.5-cyber',      '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('gpt-5.6-cyber',      '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('gpt-5.4',            '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('gpt-5.4-mini',       '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('gpt-5.4-nano',       '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('gpt-5.4-pro',        '["medium","high","xhigh","max"]'::jsonb,               'high'),
        ('gpt-5.3-codex-spark','["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('gpt-5.3-codex',      '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('gpt-5.2-codex',      '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('gpt-5.2',            '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('gpt-5.1-codex',      '["low","medium","high"]'::jsonb,                        'medium'),
        ('gpt-5.1-codex-max',  '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('gpt-5.1-codex-mini', '["low","medium","high"]'::jsonb,                        'medium'),
        ('gpt-5.1',            '["low","medium","high"]'::jsonb,                        'medium'),
        ('gpt-5-codex',        '["low","medium","high"]'::jsonb,                        'medium'),
        ('gpt-5',              '["minimal","low","medium","high"]'::jsonb,              'medium'),
        ('gpt-5-nano',         '["minimal","low","medium","high"]'::jsonb,              'medium'),
        ('codex-auto-review',  '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('swe-2',              '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('swe-2-high',         '["high"]'::jsonb,                                       'high'),
        ('swe-2-medium',       '["medium"]'::jsonb,                                     'medium'),
        ('swe-2-max',          '["max"]'::jsonb,                                        'max'),

        -- Grok（opencode.json variants）
        ('grok-4.7',           '["low","medium","high","xhigh"]'::jsonb,               'high'),
        ('grok-4.6',           '["low","medium","high","xhigh"]'::jsonb,               'high'),
        ('grok-4.5',           '["low","medium","high","xhigh"]'::jsonb,               'high'),
        ('grok-4.3',           '["low","medium","high","xhigh"]'::jsonb,               'high'),
        ('grok-build-0.1',     '["low","medium","high"]'::jsonb,                       'medium'),
        ('grok-composer-2.5-fast', '["low","medium","high"]'::jsonb,                   'medium'),
        ('grok-4.20-0309-reasoning', '["low","medium","high"]'::jsonb,                 'medium'),
        ('grok-4.20-0309-non-reasoning', '[]'::jsonb,                                  ''),
        ('grok-4.20-multi-agent-0309', '["low","medium","high"]'::jsonb,               'medium'),

        -- Claude（Anthropic output_config.effort；4.6+/5 代支持 max/xhigh）
        ('claude-opus-4-6',    '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('claude-opus-4-7',    '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('claude-opus-4-8',    '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('claude-opus-5',      '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('claude-opus-5-5',    '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('claude-sonnet-4-6',  '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('claude-sonnet-5',    '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('claude-sonnet-5-5',  '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('claude-sonnet-4-5-20250929', '["low","medium","high"]'::jsonb,               'medium'),
        ('claude-opus-4-5-20251101', '["low","medium","high"]'::jsonb,                 'medium'),
        ('claude-haiku-4-5-20251001', '["low","medium","high"]'::jsonb,                'medium'),
        ('claude-fable-5',     '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('claude-fable-5-1',   '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('claude-fable-5-2',   '["low","medium","high","xhigh","max"]'::jsonb,         'medium'),
        ('claude-haiku-5-5',   '["low","medium","high"]'::jsonb,                       'medium'),

        -- DeepSeek（GLMDeepSeekV4ReasoningEffort / Mirasim: low/high/max）
        ('deepseek-v4-pro',    '["low","high","max"]'::jsonb,                          'high'),
        ('deepseek-v4-flash',  '["low","high","max"]'::jsonb,                          'high'),
        ('deepseek-v4-flash-vision-exp', '["low","high","max"]'::jsonb,                'high'),
        ('deepseek-flash',     '["low","high","max"]'::jsonb,                          'high'),
        ('deepseek-v4.1-flash','["low","high","max"]'::jsonb,                          'high'),
        ('deepseek-v4.1-flash-free', '["low","high","max"]'::jsonb,                    'high'),
        ('deepseek-v4.1-flash-ultra-fast', '["low","high","max"]'::jsonb,              'high'),

        -- Kimi（Mirasim: low/high/max；k3 家族补充 xhigh/max）
        ('k3',                 '["low","medium","high","xhigh","max"]'::jsonb,         'high'),
        ('k3-256k',            '["low","medium","high","xhigh","max"]'::jsonb,         'high'),
        ('kimi-k3.1-pro',      '["low","medium","high","xhigh","max"]'::jsonb,         'high'),
        ('kimi-for-coding',    '["low","high","max"]'::jsonb,                          'high'),
        ('kimi-for-coding-highspeed', '["low","high","max"]'::jsonb,                   'high'),

        -- GLM（Mirasim: low/high/max；网关只接受 low/high/xhigh/max）
        ('glm-5.3',            '["low","high","xhigh","max"]'::jsonb,                  'high'),
        ('glm-5.3-flash',      '["low","high","xhigh","max"]'::jsonb,                  'high'),
        ('glm-5.3-flashx',     '["low","high","xhigh","max"]'::jsonb,                  'high'),
        ('glm-5.3-abliterated','["low","high","xhigh","max"]'::jsonb,                  'high'),
        ('glm-5.3-flash-abliterated', '["low","high","xhigh","max"]'::jsonb,           'high'),

        -- Gemini / Antigravity（thinkingLevel）
        ('gemini-4-carbon',    '["low","medium","high"]'::jsonb,                       'medium'),
        ('gemini-4-carbon-low','["low"]'::jsonb,                                       'low'),
        ('gemini-4-carbon-medium', '["medium"]'::jsonb,                                'medium'),
        ('gemini-4-carbon-high', '["high"]'::jsonb,                                    'high'),
        ('gemini-4-hydrogen',  '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('gemini-4-hydrogen-low', '["low"]'::jsonb,                                    'low'),
        ('gemini-4-hydrogen-medium', '["medium"]'::jsonb,                              'medium'),
        ('gemini-4-hydrogen-high', '["high"]'::jsonb,                                  'high'),
        ('gemini-4-hydrogen-xhigh', '["xhigh"]'::jsonb,                                'xhigh'),
        ('gemini-4-hydrogen-sonar', '["low","medium","high"]'::jsonb,                  'medium'),
        ('gemini-4-hydrogen-tiered-high', '["high"]'::jsonb,                           'high'),
        ('gemini-4-hydrogen-tiered-xhigh', '["xhigh"]'::jsonb,                         'xhigh'),
        ('gemini-4-neon',      '["low","medium","high","xhigh"]'::jsonb,               'medium'),
        ('gemini-4-neon-low',  '["low"]'::jsonb,                                       'low'),
        ('gemini-4-neon-medium', '["medium"]'::jsonb,                                  'medium'),
        ('gemini-4-neon-high', '["high"]'::jsonb,                                      'high'),
        ('gemini-4-neon-xhigh','["xhigh"]'::jsonb,                                     'xhigh'),
        ('gemini-3.1-pro',     '["low","medium","high"]'::jsonb,                       'medium'),
        ('gemini-3.1-pro-low', '["low"]'::jsonb,                                       'low'),
        ('gemini-3.1-pro-high','["high"]'::jsonb,                                      'high'),
        ('gemini-3.1-pro-preview', '["low","medium","high"]'::jsonb,                   'medium'),
        ('gemini-3.1-pro-preview-customtools', '["low","medium","high"]'::jsonb,       'medium'),
        ('gemini-3.5-flash',   '["low","medium","high"]'::jsonb,                       'medium'),
        ('gemini-3.6-flash',   '["low","medium","high"]'::jsonb,                       'medium'),
        ('gemini-3.6-flash-high', '["high"]'::jsonb,                                   'high'),
        ('gemini-3.7-flash',   '["low","medium","high"]'::jsonb,                       'medium'),
        ('gemini-3.7-flash-high', '["high"]'::jsonb,                                   'high'),
        ('gemini-3.8-flash',   '["low","medium","high"]'::jsonb,                       'medium'),
        ('gemini-3.8-flash-high', '["high"]'::jsonb,                                   'high')
)
UPDATE models m
SET supported_reasoning_levels = cfg.levels,
    default_reasoning_level = cfg.def
FROM cfg
WHERE m.id = cfg.id
  AND m.supported_reasoning_levels = '[]'::jsonb
  AND m.default_reasoning_level = '';
