-- 244: 补齐模型注册表的展示与能力元数据。
--
-- 背景：模型注册表(models)在 216/236 播种时，大量兼容 ID 只写了价格行，platform/display_name/
-- family/owned_by/思考档位等能力字段留空；后台「模型注册表」里这些行显示为「仅计费」或空白。
-- 本迁移按模型 ID 回填缺失字段，并把几条误归到 openai/Muse 的兼容模型改回真实厂商平台。
--
-- 口径：
--   * 只补空字段（platform/display_name/family/owned_by 为空时写入）；
--   * 平台修正仅针对明确的兼容模型（deepseek/glm/minimax/muse 变体）；
--   * max_context_window 缺省等于 context_window；doubao-embedding-vision 无可靠上限，保持 NULL；
--   * 思考档位沿用 240/241 的既有口径，仅为空行回填；is_reasoning 在有档位时置 true；
--   * 不触碰价格、别名、启用状态和 notes。重复执行无副作用。
--
-- 校验：末尾断言所有启用模型都有 platform/display_name/family/owned_by（doubao 上下文除外）。

WITH meta(id, platform, display_name, family, owned_by, max_context_window, levels, default_level, is_reasoning) AS (
    VALUES
    ('amazon-ergo-1.0', 'amazon', 'Amazon Ergo 1.0', 'amazon', 'amazon', 1048576, '[]'::jsonb, '', FALSE),
    ('bge-m3', 'bge', 'BGE M3', 'bge', 'baai', 8192, '[]'::jsonb, '', FALSE),
    ('big-pickle', 'opencode', 'Big Pickle', 'opencode', 'opencode', 200000, '[]'::jsonb, '', FALSE),
    ('claude-3-5-haiku', 'anthropic', 'Claude 3.5 Haiku', 'claude', 'anthropic', 200000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('claude-3-5-sonnet', 'anthropic', 'Claude 3.5 Sonnet', 'claude', 'anthropic', 200000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('claude-3-haiku', 'anthropic', 'Claude 3 Haiku', 'claude', 'anthropic', 200000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('claude-3-opus', 'anthropic', 'Claude 3 Opus', 'claude', 'anthropic', 200000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('claude-fable-5', 'anthropic', 'Claude Fable 5', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-fable-5-1', 'anthropic', 'Claude Fable 5.1', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-fable-5-2', 'anthropic', 'Claude Fable 5.2', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-haiku-4-5', 'anthropic', 'Claude Haiku 4.5', 'claude', 'anthropic', 200000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('claude-haiku-4-5-20251001', 'anthropic', 'Claude Haiku 4.5', 'claude', 'anthropic', 200000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('claude-haiku-5-5', 'anthropic', 'Claude Haiku 5.5', 'claude', 'anthropic', 1000000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('claude-opus-4-5', 'anthropic', 'Claude Opus 4.5', 'claude', 'anthropic', 200000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('claude-opus-4-5-20251101', 'anthropic', 'Claude Opus 4.5', 'claude', 'anthropic', 200000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('claude-opus-4-6', 'anthropic', 'Claude Opus 4.6', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-opus-4-7', 'anthropic', 'Claude Opus 4.7', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-opus-4-8', 'anthropic', 'Claude Opus 4.8', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-opus-4.5', 'anthropic', 'Claude Opus 4.5', 'claude', 'anthropic', 200000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('claude-opus-4.6', 'anthropic', 'Claude Opus 4.6', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-opus-4.7', 'anthropic', 'Claude Opus 4.7', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-opus-4.8', 'anthropic', 'Claude Opus 4.8', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-opus-5', 'anthropic', 'Claude Opus 5', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-opus-5-5', 'anthropic', 'Claude Opus 5.5', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-sonnet-4', 'anthropic', 'Claude Sonnet 4', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-sonnet-4-5-20250929', 'anthropic', 'Claude Sonnet 4.5', 'claude', 'anthropic', 200000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('claude-sonnet-4-6', 'anthropic', 'Claude Sonnet 4.6', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-sonnet-5', 'anthropic', 'Claude Sonnet 5', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('claude-sonnet-5-5', 'anthropic', 'Claude Sonnet 5.5', 'claude', 'anthropic', 1000000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('codestral-embed', 'mistral', 'Codestral Embed', 'mistral', 'mistral', 8192, '[]'::jsonb, '', FALSE),
    ('codex-auto-review', 'openai', 'Codex Auto Review', 'codex', 'openai', 1050000, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('cohere-embed-v5-fast', 'cohere', 'Embed 5 Fast', 'cohere', 'cohere', 128000, '[]'::jsonb, '', FALSE),
    ('cohere-embed-v5-pro', 'cohere', 'Embed 5 Pro', 'cohere', 'cohere', 128000, '[]'::jsonb, '', FALSE),
    ('deepseek-v4-1-flash-1017-uncensored', 'deepseek', 'deepseek-v4-1-flash-1017-uncensored', 'deepseek-v4', 'deepseek', 1048576, '[]'::jsonb, '', FALSE),
    ('deepseek-v4.1-flash-1017', 'deepseek', 'DeepSeek V4.1 Flash 1017', 'deepseek-v4.1', 'deepseek', 1000000, '["none","minimal","low","medium","high","xhigh","max","ultra"]'::jsonb, 'high', TRUE),
    ('deepseek-v4.1-flash-1017-uncensored', 'deepseek', 'deepseek-v4.1-flash-1017-uncensored', 'deepseek-v4.1', 'deepseek', 1048576, '[]'::jsonb, '', FALSE),
    ('deepseek-v4.1-flash-abliterated', 'deepseek', 'deepseek-v4.1-flash-abliterated', 'deepseek-v4.1', 'deepseek', 1048576, '[]'::jsonb, '', FALSE),
    ('deepseek-v4.1-flash-abliterated-free', 'deepseek', 'deepseek-v4.1-flash-abliterated-free', 'deepseek-v4.1', 'deepseek', 1048576, '[]'::jsonb, '', FALSE),
    ('deepseek-v4.1-flash-fast', 'deepseek', 'deepseek-v4.1-flash-fast', 'deepseek-v4.1', 'deepseek', 1048576, '["none","minimal","low","medium","high","xhigh","max","ultra"]'::jsonb, 'high', TRUE),
    ('deepseek-v4.1-flash-ultra-fast', 'deepseek', 'DeepSeek V4.1 Flash 1214 Ultra Fast', 'deepseek-v4.1', 'deepseek', 1000000, '["none","minimal","low","medium","high","xhigh","max","ultra"]'::jsonb, 'high', TRUE),
    ('doubao-embedding-vision', 'doubao', 'Doubao Embedding Vision', 'doubao', 'bytedance', NULL, '[]'::jsonb, '', FALSE),
    ('flint-v1.1-free', 'opencode', 'Flint 1.1 Free', 'opencode', 'opencode', 262144, '[]'::jsonb, '', FALSE),
    ('gemini-4-carbon', 'gemini', 'Gemini 4 Carbon', 'gemini', 'google', 1048576, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('gemini-4-carbon-high', 'gemini', 'Gemini 4 Carbon High', 'gemini', 'google', 1048576, '["high"]'::jsonb, 'high', TRUE),
    ('gemini-4-carbon-low', 'gemini', 'Gemini 4 Carbon Low', 'gemini', 'google', 1048576, '["low"]'::jsonb, 'low', TRUE),
    ('gemini-4-carbon-medium', 'gemini', 'Gemini 4 Carbon Medium', 'gemini', 'google', 1048576, '["medium"]'::jsonb, 'medium', TRUE),
    ('gemini-4-hydrogen', 'gemini', 'Gemini 4 Hydrogen', 'gemini', 'google', 1048576, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('gemini-4-hydrogen-high', 'gemini', 'Gemini 4 Hydrogen High', 'gemini', 'google', 1048576, '["high"]'::jsonb, 'high', TRUE),
    ('gemini-4-hydrogen-low', 'gemini', 'Gemini 4 Hydrogen Low', 'gemini', 'google', 1048576, '["low"]'::jsonb, 'low', TRUE),
    ('gemini-4-hydrogen-medium', 'gemini', 'Gemini 4 Hydrogen Medium', 'gemini', 'google', 1048576, '["medium"]'::jsonb, 'medium', TRUE),
    ('gemini-4-hydrogen-sonar', 'gemini', 'Gemini 4 Hydrogen Sonar', 'gemini', 'google', 1048576, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('gemini-4-hydrogen-tiered-high', 'gemini', 'Gemini 4 Hydrogen Tiered High', 'gemini', 'google', 1048576, '["high"]'::jsonb, 'high', TRUE),
    ('gemini-4-hydrogen-tiered-xhigh', 'gemini', 'Gemini 4 Hydrogen Tiered Xhigh', 'gemini', 'google', 1048576, '["xhigh"]'::jsonb, 'xhigh', TRUE),
    ('gemini-4-hydrogen-xhigh', 'gemini', 'Gemini 4 Hydrogen Xhigh', 'gemini', 'google', 1048576, '["xhigh"]'::jsonb, 'xhigh', TRUE),
    ('gemini-4-neon', 'gemini', 'Gemini 4 Neon', 'gemini', 'google', 1048576, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('gemini-4-neon-high', 'gemini', 'Gemini 4 Neon High', 'gemini', 'google', 1048576, '["high"]'::jsonb, 'high', TRUE),
    ('gemini-4-neon-low', 'gemini', 'Gemini 4 Neon Low', 'gemini', 'google', 1048576, '["low"]'::jsonb, 'low', TRUE),
    ('gemini-4-neon-medium', 'gemini', 'Gemini 4 Neon Medium', 'gemini', 'google', 1048576, '["medium"]'::jsonb, 'medium', TRUE),
    ('gemini-4-neon-xhigh', 'gemini', 'Gemini 4 Neon Xhigh', 'gemini', 'google', 1048576, '["xhigh"]'::jsonb, 'xhigh', TRUE),
    ('gemini-decision-1', 'gemini', 'Gemini Decision 1', 'gemini', 'google', 262144, '[]'::jsonb, '', FALSE),
    ('gemini-pro-agent', 'gemini', 'Gemini Pro Agent', 'gemini', 'google', 1048576, '[]'::jsonb, '', FALSE),
    ('glm-4-32b-0414-128k', 'glm', 'GLM-4 32B 0414 128K', 'glm', 'zhipuai', 128000, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-4.5', 'glm', 'GLM-4.5', 'glm', 'zhipuai', 131072, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-4.5-air', 'glm', 'GLM-4.5 Air', 'glm', 'zhipuai', 131072, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-4.5-airx', 'glm', 'GLM-4.5 AirX', 'glm', 'zhipuai', 128000, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-4.5-flash', 'glm', 'GLM-4.5 Flash', 'glm', 'zhipuai', 131072, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-4.5-x', 'glm', 'GLM-4.5 X', 'glm', 'zhipuai', 128000, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-4.6', 'glm', 'GLM-4.6', 'glm', 'zhipuai', 202752, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-4.7', 'glm', 'GLM-4.7', 'glm', 'zhipuai', 202752, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-4.7-flash', 'glm', 'GLM-4.7 Flash', 'glm', 'zhipuai', 202752, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-4.7-flashx', 'glm', 'GLM-4.7 FlashX', 'glm', 'zhipuai', 202752, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-5', 'glm', 'GLM-5', 'glm', 'zhipuai', 202752, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-5-turbo', 'glm', 'GLM-5 Turbo', 'glm', 'zhipuai', 202752, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-5.1', 'glm', 'GLM-5.1', 'glm', 'zhipuai', 202752, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-5.3', 'glm', 'GLM-5.3', 'glm', 'zhipuai', 1000000, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-5.3-abliterated', 'glm', 'glm-5.3-abliterated', 'glm', 'zhipuai', 1048576, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-5.3-flash', 'glm', 'GLM-5.3-Flash', 'glm', 'zhipuai', 1000000, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-5.3-flash-abliterated', 'glm', 'glm-5.3-flash-abliterated', 'glm', 'zhipuai', 1048576, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('glm-5.3-flashx', 'glm', 'GLM-5.3-FlashX', 'glm', 'zhipuai', 1000000, '["low","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('gpt-5.2', 'openai', 'GPT-5.2', 'gpt-5.2', 'openai', 400000, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('gpt-5.3-codex', 'openai', 'GPT-5.3 Codex', 'gpt-5.3', 'openai', 400000, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('gpt-5.4', 'openai', 'GPT-5.4', 'gpt-5.4', 'openai', 1050000, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('gpt-5.4-mini', 'openai', 'GPT-5.4 Mini', 'gpt-5.4', 'openai', 400000, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('gpt-5.4-nano', 'openai', 'GPT-5.4 Nano', 'gpt-5.4', 'openai', 400000, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('gpt-5.5', 'openai', 'GPT-5.5', 'gpt-5.5', 'openai', 1050000, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('gpt-5.5-cyber', 'openai', 'GPT-5.5 Cyber', 'gpt-5.5', 'openai', 400000, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('gpt-5.5-pro', 'openai', 'GPT-5.5 Pro', 'gpt-5.5', 'openai', 1050000, '["medium","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('gpt-5.6', 'openai', 'GPT-5.6', 'gpt-5.6', 'openai', 1050000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('gpt-5.6-cyber', 'openai', 'GPT-5.6 Cyber', 'gpt-5.6', 'openai', 400000, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('gpt-5.6-luna', 'openai', 'GPT-5.6 Luna', 'gpt-5.6', 'openai', 1050000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('gpt-5.6-sol', 'openai', 'GPT-5.6 Sol', 'gpt-5.6', 'openai', 1050000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('gpt-5.6-terra', 'openai', 'GPT-5.6 Terra', 'gpt-5.6', 'openai', 1050000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('gpt-6', 'openai', 'GPT-6', 'gpt-6', 'openai', 1050000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('gpt-6-astra', 'openai', 'GPT-6 Astra', 'gpt-6', 'openai', 872000, '["low","medium","high","xhigh","max","ultra"]'::jsonb, 'low', TRUE),
    ('gpt-6-luna', 'openai', 'GPT-6 Luna', 'gpt-6', 'openai', 1050000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('gpt-6-luna-decision', 'openai', 'GPT 6 Luna Decision', 'gpt-6', 'openai', 1050000, '[]'::jsonb, '', FALSE),
    ('gpt-6-sol', 'openai', 'GPT-6 Sol', 'gpt-6', 'openai', 1050000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('gpt-6.1-sol', 'openai', 'GPT-6.1 Sol', 'gpt-6', 'openai', 1050000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('gpt-6.1-terra', 'openai', 'GPT-6.1 Terra', 'gpt-6', 'openai', 1050000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('gpt-6.2-astra', 'openai', 'GPT-6.2 Astra', 'gpt-6', 'openai', 1050000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('gpt-6.2-sol', 'openai', 'GPT-6.2 Sol', 'gpt-6', 'openai', 1050000, '["low","medium","high","xhigh","max"]'::jsonb, 'medium', TRUE),
    ('gpt-6.3-astra', 'openai', 'GPT-6.3 Astra', 'gpt-6', 'openai', 1050000, '["low","medium","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('gpt-image-2', 'openai', 'GPT Image 2', 'gpt-image', 'openai', 272000, '[]'::jsonb, '', FALSE),
    ('grok-4.20-0309-reasoning', 'grok', 'Grok 4.20 Reasoning', 'grok-4.20', 'xai', 1000000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('grok-4.20-multi-agent-0309', 'grok', 'Grok 4.20 Multi Agent', 'grok-4.20', 'xai', 1000000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('grok-4.20-non-reasoning', 'grok', 'Grok 4.20 Non Reasoning', 'grok-4.20', 'xai', 1000000, '[]'::jsonb, '', FALSE),
    ('grok-4.20-reasoning', 'grok', 'Grok 4.20 Reasoning', 'grok-4.20', 'xai', 1000000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('grok-4.3', 'grok', 'Grok 4.3', 'grok', 'xai', 1000000, '["low","medium","high","xhigh"]'::jsonb, 'high', TRUE),
    ('grok-4.5', 'grok', 'Grok 4.5', 'grok', 'xai', 500000, '["low","medium","high","xhigh"]'::jsonb, 'high', TRUE),
    ('grok-4.6', 'grok', 'Grok 4.6', 'grok', 'xai', 500000, '["low","medium","high","xhigh"]'::jsonb, 'high', TRUE),
    ('grok-4.7', 'grok', 'Grok 4.7', 'grok', 'xai', 500000, '["low","medium","high","xhigh"]'::jsonb, 'high', TRUE),
    ('hy4-flash-free', 'opencode', 'Hy4 flash Free', 'opencode', 'opencode', 1048576, '[]'::jsonb, '', FALSE),
    ('iceman-free', 'opencode', 'Iceman Free', 'opencode', 'opencode', 262144, '[]'::jsonb, '', FALSE),
    ('jev-1.13', 'typesafe', 'Jev 1.13', 'jev', 'typesafe', 64000, '[]'::jsonb, '', FALSE),
    ('jev-1.13-free', 'typesafe', 'Jev 1.13 Free', 'jev', 'typesafe', 64000, '[]'::jsonb, '', FALSE),
    ('jev-1.14', 'typesafe', 'Jev 1.14', 'jev', 'typesafe', 64000, '[]'::jsonb, '', FALSE),
    ('kimi-k2', 'kimi', 'Kimi K2', 'kimi', 'moonshot', 262144, '["low","high","max"]'::jsonb, 'high', TRUE),
    ('kimi-k2-thinking', 'kimi', 'Kimi K2 Thinking', 'kimi', 'moonshot', 262144, '["low","high","max"]'::jsonb, 'high', TRUE),
    ('kimi-k2.5', 'kimi', 'Kimi K2.5', 'kimi', 'moonshot', 262144, '["low","high","max"]'::jsonb, 'high', TRUE),
    ('kimi-k2.6', 'kimi', 'Kimi K2.6', 'kimi', 'moonshot', 262144, '["low","high","max"]'::jsonb, 'high', TRUE),
    ('kimi-k3', 'kimi', 'Kimi K3', 'kimi-k3', 'moonshot', 1048576, '["low","medium","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('mimo-v2.5', 'mimo', 'MiMo V2.5', 'mimo', 'xiaomi', 1000000, '[]'::jsonb, '', FALSE),
    ('mimo-v2.5-pro', 'mimo', 'MiMo V2.5 Pro', 'mimo', 'xiaomi', 1000000, '[]'::jsonb, '', FALSE),
    ('mimo-v2.6-flash-free', 'mimo', 'MiMo-V2.6-Flash Free', 'mimo', 'xiaomi', 200000, '[]'::jsonb, '', FALSE),
    ('minimax-m2', 'minimax', 'MiniMax M2', 'minimax', 'minimax', 204800, '[]'::jsonb, '', FALSE),
    ('minimax-m2.1', 'minimax', 'MiniMax M2.1', 'minimax', 'minimax', 204800, '[]'::jsonb, '', FALSE),
    ('minimax-m2.5', 'minimax', 'MiniMax M2.5', 'minimax', 'minimax', 204800, '[]'::jsonb, '', FALSE),
    ('minimax-m2.7', 'minimax', 'MiniMax M2.7', 'minimax', 'minimax', 204800, '[]'::jsonb, '', FALSE),
    ('minimax-m2.7-highspeed', 'minimax', 'MiniMax M2.7 HighSpeed', 'minimax', 'minimax', 204800, '[]'::jsonb, '', FALSE),
    ('minimax-m3', 'minimax', 'MiniMax M3', 'minimax', 'minimax', 512000, '[]'::jsonb, '', FALSE),
    ('minimax-m3.1-flash', 'minimax', 'minimax-m3.1-flash', 'minimax', 'minimax', 1048576, '[]'::jsonb, 'high', FALSE),
    ('mistral-embed', 'mistral', 'Mistral Embed', 'mistral', 'mistral', 8000, '[]'::jsonb, '', FALSE),
    ('mistral-large-4', 'mistral', 'Mistral Large 4', 'mistral', 'mistral', 524288, '[]'::jsonb, '', FALSE),
    ('muse-ember-1.0', 'muse', 'Muse Ember 1.0', 'muse', 'muse', 1048576, '[]'::jsonb, '', FALSE),
    ('muse-ember-1.1-free', 'muse', 'Muse Ember 1.1 Free', 'muse', 'muse', 1048576, '[]'::jsonb, '', FALSE),
    ('muse-spark-1.2', 'muse', 'Muse Spark 1.2', 'muse', 'muse', 1048576, '[]'::jsonb, '', FALSE),
    ('muse-spark-1.3', 'muse', 'Muse Spark 1.3', 'muse', 'muse', 1048576, '[]'::jsonb, '', FALSE),
    ('muse-wonder-1.0', 'muse', 'Muse Wonder 1.0', 'muse', 'muse', 1048576, '[]'::jsonb, '', FALSE),
    ('nemotron-3.5-lightning-free', 'nvidia', 'Nemotron 3.5 Lightning Free', 'nemotron', 'nvidia', 262144, '[]'::jsonb, '', FALSE),
    ('nemotron-3.5-super-vl-free', 'nvidia', 'Nemotron 3.5 Super VL Free', 'nemotron', 'nvidia', 1048576, '[]'::jsonb, '', FALSE),
    ('qwen3-embedding-8b', 'qwen', 'Qwen3 Embedding 8B', 'qwen', 'alibaba', 32768, '[]'::jsonb, '', FALSE),
    ('qwen3.5-plus', 'qwen', 'Qwen3.5 Plus', 'qwen', 'alibaba', 262144, '[]'::jsonb, '', FALSE),
    ('qwen3.6-plus', 'qwen', 'Qwen3.6 Plus', 'qwen', 'alibaba', 262144, '[]'::jsonb, '', FALSE),
    ('qwen3.7-max', 'qwen', 'Qwen3.7 Max', 'qwen', 'alibaba', 1000000, '[]'::jsonb, '', FALSE),
    ('qwen3.8-flash', 'qwen', 'Qwen3.8 Flash', 'qwen', 'alibaba', 1000000, '[]'::jsonb, '', FALSE),
    ('qwen3.8-max', 'qwen', 'Qwen3.8 Max', 'qwen', 'alibaba', 262144, '[]'::jsonb, '', FALSE),
    ('qwen3.8-omni-flash', 'qwen', 'Qwen3.8 Omni Flash', 'qwen', 'alibaba', 1000000, '[]'::jsonb, '', FALSE),
    ('subq-savant-1.4-free', 'opencode', 'SubQ Savant 1.4 Free', 'opencode', 'opencode', 4194304, '[]'::jsonb, '', FALSE),
    ('swe-2', 'openai', 'SWE-2', 'swe-2', 'openai', 272000, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('tidepool-alpha-free', 'opencode', 'Tidepool Alpha Free', 'opencode', 'opencode', 1048576, '[]'::jsonb, '', FALSE),
    ('voyage-4', 'voyage', 'voyage-4', 'voyage', 'voyage', 32000, '[]'::jsonb, '', FALSE),
    ('voyage-code-4', 'voyage', 'voyage-code-4', 'voyage', 'voyage', 32000, '[]'::jsonb, '', FALSE),
    ('deepseek-v4.1-flash-free', 'deepseek', 'DeepSeek V4.1 Flash 1214 Free', 'deepseek-v4.1', 'deepseek', 200000, '["none","minimal","low","medium","high","xhigh","max","ultra"]'::jsonb, 'high', TRUE),
    ('gemini-3.5-flash-lite', 'gemini', 'Gemini 3.5 Flash Lite', 'gemini', 'google', 1048576, '[]'::jsonb, '', FALSE),
    ('gemini-3.8-flash-lite-tts', 'gemini', 'Gemini 3.8 Flash Lite TTS', 'gemini', 'google', 8192, '[]'::jsonb, '', FALSE),
    ('gemini-3.8-flash-tts', 'gemini', 'Gemini 3.8 Flash TTS', 'gemini', 'google', 8192, '[]'::jsonb, '', FALSE),
    ('gemini-embedding-001', 'gemini', 'Gemini Embedding 001', 'gemini', 'google', NULL, '[]'::jsonb, '', FALSE),
    ('gemini-embedding-2', 'gemini', 'Gemini Embedding 2', 'gemini', 'google', NULL, '[]'::jsonb, '', FALSE),
    ('gemini-nano-banana-2.1', 'gemini', 'Nano Banana 2.1', 'gemini', 'google', NULL, '[]'::jsonb, '', FALSE),
    ('gemini-nano-banana-3', 'gemini', 'Nano Banana 3', 'gemini', 'google', NULL, '[]'::jsonb, '', FALSE),
    ('gemini-transcribe-1', 'gemini', 'Gemini Transcribe 1', 'gemini', 'google', NULL, '[]'::jsonb, '', FALSE),
    ('gpt-5', 'openai', 'GPT 5', 'gpt-5', 'openai', 400000, '["minimal","low","medium","high"]'::jsonb, 'medium', TRUE),
    ('gpt-5-codex', 'openai', 'GPT 5 Codex', 'gpt-5', 'openai', 400000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('gpt-5-nano', 'openai', 'GPT 5 Nano', 'gpt-5', 'openai', 400000, '["minimal","low","medium","high"]'::jsonb, 'medium', TRUE),
    ('gpt-5.1', 'openai', 'GPT 5.1', 'gpt-5.1', 'openai', 400000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('gpt-5.1-codex', 'openai', 'GPT 5.1 Codex', 'gpt-5.1', 'openai', 400000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('gpt-5.1-codex-max', 'openai', 'GPT 5.1 Codex Max', 'gpt-5.1', 'openai', 400000, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('gpt-5.1-codex-mini', 'openai', 'GPT 5.1 Codex Mini', 'gpt-5.1', 'openai', 400000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('gpt-5.2-codex', 'openai', 'GPT 5.2 Codex', 'gpt-5.2', 'openai', 400000, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('gpt-5.3-codex-spark', 'openai', 'GPT 5.3 Codex Spark', 'gpt-5.3', 'openai', 128000, '["low","medium","high","xhigh"]'::jsonb, 'medium', TRUE),
    ('gpt-5.4-pro', 'openai', 'GPT 5.4 Pro', 'gpt-5.4', 'openai', 1050000, '["medium","high","xhigh","max"]'::jsonb, 'high', TRUE),
    ('gpt-image-2.5-sunburst', 'openai', 'GPT Image 2.5 Sunburst', 'gpt-image', 'openai', NULL, '[]'::jsonb, '', FALSE),
    ('grok-4.20-0309-non-reasoning', 'grok', 'Grok 4.20 Non Reasoning', 'grok-4.20', 'xai', NULL, '[]'::jsonb, '', FALSE),
    ('grok-build-0.1', 'grok', 'Grok Build 0.1', 'grok', 'xai', 256000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('grok-composer-2.5-fast', 'grok', 'Grok Composer 2.5 Fast', 'grok', 'xai', 500000, '["low","medium","high"]'::jsonb, 'medium', TRUE),
    ('grok-imagine', 'grok', 'Grok Imagine', 'grok', 'xai', 64000, '[]'::jsonb, '', FALSE),
    ('grok-imagine-edit', 'grok', 'Grok Imagine Edit', 'grok', 'xai', 16000, '[]'::jsonb, '', FALSE),
    ('grok-imagine-image', 'grok', 'Grok Imagine Image', 'grok', 'xai', 16000, '[]'::jsonb, '', FALSE),
    ('grok-imagine-image-2.0', 'grok', 'Grok Imagine Image 2.0', 'grok', 'xai', 64000, '[]'::jsonb, '', FALSE),
    ('grok-imagine-image-quality', 'grok', 'Grok Imagine Image Quality', 'grok', 'xai', 16000, '[]'::jsonb, '', FALSE),
    ('grok-imagine-video', 'grok', 'Grok Imagine Video', 'grok', 'xai', 1024, '[]'::jsonb, '', FALSE),
    ('grok-imagine-video-1.5', 'grok', 'Grok Imagine Video 1.5', 'grok', 'xai', 1024, '[]'::jsonb, '', FALSE),
    ('hinoki-offensive', 'openai', 'Hinoki Offensive', 'openai', 'openai', 1048576, '[]'::jsonb, '', FALSE),
    ('swe-2-high', 'openai', 'SWE-2 High', 'swe-2', 'cognition', 272000, '["high"]'::jsonb, 'high', TRUE),
    ('swe-2-max', 'openai', 'SWE-2 Max', 'swe-2', 'cognition', 272000, '["max"]'::jsonb, 'max', TRUE),
    ('swe-2-medium', 'openai', 'SWE-2 Medium', 'swe-2', 'cognition', 272000, '["medium"]'::jsonb, 'medium', TRUE),
    ('text-embedding-3-large', 'openai', 'text-embedding-3-large', 'text-embedding', 'openai', 8191, '[]'::jsonb, '', FALSE),
    ('text-embedding-3-small', 'openai', 'text-embedding-3-small', 'text-embedding', 'openai', 8191, '[]'::jsonb, '', FALSE)

)
UPDATE models m
SET platform = CASE
        WHEN COALESCE(NULLIF(m.platform, ''), '') = '' THEN meta.platform
        WHEN m.id IN (
            'deepseek-v4-1-flash-1017-uncensored',
            'deepseek-v4.1-flash-1017-uncensored',
            'deepseek-v4.1-flash-abliterated',
            'deepseek-v4.1-flash-abliterated-free',
            'glm-5.3-abliterated',
            'glm-5.3-flash-abliterated',
            'minimax-m3.1-flash',
            'muse-spark-1.2'
        ) THEN meta.platform
        ELSE m.platform
    END,
    display_name = CASE
        WHEN COALESCE(NULLIF(m.display_name, ''), '') = '' OR m.display_name = m.id THEN meta.display_name
        ELSE m.display_name
    END,
    family = COALESCE(NULLIF(m.family, ''), meta.family),
    owned_by = COALESCE(NULLIF(m.owned_by, ''), meta.owned_by),
    max_context_window = COALESCE(m.max_context_window, meta.max_context_window),
    supported_reasoning_levels = CASE
        WHEN m.supported_reasoning_levels = '[]'::jsonb AND m.default_reasoning_level = '' THEN meta.levels
        ELSE m.supported_reasoning_levels
    END,
    default_reasoning_level = CASE
        WHEN m.supported_reasoning_levels = '[]'::jsonb AND m.default_reasoning_level = '' THEN meta.default_level
        ELSE m.default_reasoning_level
    END,
    is_reasoning = CASE
        WHEN m.supported_reasoning_levels = '[]'::jsonb AND m.default_reasoning_level = '' THEN meta.is_reasoning
        ELSE m.is_reasoning
    END,
    updated_at = NOW()
FROM meta
WHERE m.id = meta.id
  AND (
        COALESCE(NULLIF(m.platform, ''), '') = ''
        OR (m.id IN (
            'deepseek-v4-1-flash-1017-uncensored',
            'deepseek-v4.1-flash-1017-uncensored',
            'deepseek-v4.1-flash-abliterated',
            'deepseek-v4.1-flash-abliterated-free',
            'glm-5.3-abliterated',
            'glm-5.3-flash-abliterated',
            'minimax-m3.1-flash',
            'muse-spark-1.2'
        ) AND m.platform IS DISTINCT FROM meta.platform)
        OR COALESCE(NULLIF(m.display_name, ''), '') = ''
        OR (m.display_name = m.id AND meta.display_name <> m.id)
        OR COALESCE(NULLIF(m.family, ''), '') = ''
        OR COALESCE(NULLIF(m.owned_by, ''), '') = ''
        OR (m.max_context_window IS NULL AND meta.max_context_window IS NOT NULL)
        OR (m.supported_reasoning_levels = '[]'::jsonb AND m.default_reasoning_level = '' AND (meta.levels <> '[]'::jsonb OR meta.default_level <> ''))
  );

-- 一致性断言：启用模型不能有空的 platform/display_name/family/owned_by。
DO $$
DECLARE
    bad int;
BEGIN
    SELECT count(*) INTO bad
    FROM models
    WHERE enabled AND NOT retired
      AND (trim(coalesce(platform, '')) = ''
           OR trim(coalesce(display_name, '')) = ''
           OR trim(coalesce(family, '')) = ''
           OR trim(coalesce(owned_by, '')) = '');
    IF bad > 0 THEN
        RAISE EXCEPTION '244 model metadata backfill incomplete: % active models still missing identity fields', bad;
    END IF;
END $$;
