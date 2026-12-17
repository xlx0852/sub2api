-- 237: 补录 OpenCode Console 剩余可按 token 计价的音频模型，并为有长上下文档位的模型写入 context_tiers。
--
-- 来源：https://opencode.ai/docs/console/models（2026-12-17 抓取，USD / 1M tokens）。
-- 说明：
--   * Gemini Transcribe 1 / Gemini 3.8 Flash TTS / Gemini 3.8 Flash Lite TTS 按 token 计价，
--     可直接落 model_prices 默认行（input/output）。
--   * 按分钟计费（GPT-Transcribe / Whisper / Voxtral 等）与按字符计费（Sonic 3 等）的音频模型
--     当前网关没有对应端点，model_prices 也没有分钟/字符计量单位，故不落行（见 236 注释）。
--   * context_tiers 记录 OpenCode 长上下文档位倍率（短档 1.0，超过阈值整单乘倍率）：
--       claude-haiku-5-5    (>100K ×5)
--       muse-ember-1.0      (>200K ×3)
--       gpt-6-luna-decision (>272K ×2)
--     行本身仍以短上下文基准价作主字段，符合既有 model_prices 口径。
-- 幂等：INSERT ON CONFLICT DO NOTHING；context_tiers 仅当为空数组时更新；末尾断言。

INSERT INTO models (id, platform, display_name, family, owned_by, context_window, max_context_window, media, is_reasoning, enabled, retired, is_default_chat, is_default_test, upstream_id, notes) VALUES ('gemini-transcribe-1', 'gemini', 'Gemini Transcribe 1', '', '', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, '', 'opencode console pricing (2026-12-17); audio transcription; billed per token') ON CONFLICT (id) DO NOTHING;
INSERT INTO models (id, platform, display_name, family, owned_by, context_window, max_context_window, media, is_reasoning, enabled, retired, is_default_chat, is_default_test, upstream_id, notes) VALUES ('gemini-3.8-flash-tts', 'gemini', 'Gemini 3.8 Flash TTS', '', '', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, '', 'opencode console pricing (2026-12-17); text-to-speech; billed per token; prices double 2027-01-01') ON CONFLICT (id) DO NOTHING;
INSERT INTO models (id, platform, display_name, family, owned_by, context_window, max_context_window, media, is_reasoning, enabled, retired, is_default_chat, is_default_test, upstream_id, notes) VALUES ('gemini-3.8-flash-lite-tts', 'gemini', 'Gemini 3.8 Flash Lite TTS', '', '', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, '', 'opencode console pricing (2026-12-17); text-to-speech; billed per token; prices double 2027-01-01') ON CONFLICT (id) DO NOTHING;

-- Gemini Transcribe 1: $1.25 input / $7.50 output per 1M tokens.
INSERT INTO model_prices (model_id, group_id, billing_mode, currency, fx_mode, input_price, output_price, cache_write_price, cache_read_price, input_price_priority, output_price_priority, image_output_price, per_request_price) VALUES ('gemini-transcribe-1', NULL, 'token', 'USD', 'manual', 0.00000125, 0.0000075, NULL, NULL, NULL, NULL, NULL, NULL) ON CONFLICT (model_id) WHERE group_id IS NULL DO NOTHING;
-- Gemini 3.8 Flash TTS: $0.50 input / $9.00 audio output per 1M tokens.
INSERT INTO model_prices (model_id, group_id, billing_mode, currency, fx_mode, input_price, output_price, cache_write_price, cache_read_price, input_price_priority, output_price_priority, image_output_price, per_request_price) VALUES ('gemini-3.8-flash-tts', NULL, 'token', 'USD', 'manual', 0.0000005, 0.000009, NULL, NULL, NULL, NULL, NULL, NULL) ON CONFLICT (model_id) WHERE group_id IS NULL DO NOTHING;
-- Gemini 3.8 Flash Lite TTS: $0.50 input / $6.00 audio output per 1M tokens.
INSERT INTO model_prices (model_id, group_id, billing_mode, currency, fx_mode, input_price, output_price, cache_write_price, cache_read_price, input_price_priority, output_price_priority, image_output_price, per_request_price) VALUES ('gemini-3.8-flash-lite-tts', NULL, 'token', 'USD', 'manual', 0.0000005, 0.000006, NULL, NULL, NULL, NULL, NULL, NULL) ON CONFLICT (model_id) WHERE group_id IS NULL DO NOTHING;

-- 长上下文分档（只有空数组的行才更新，避免覆盖运维手工配置）。
UPDATE model_prices
SET context_tiers = '[{"min":0,"max":100000,"multiplier":1.0},{"min":100000,"max":null,"multiplier":5.0}]'::jsonb,
    updated_at = NOW()
WHERE model_id = 'claude-haiku-5-5' AND group_id IS NULL AND context_tiers = '[]'::jsonb;

UPDATE model_prices
SET context_tiers = '[{"min":0,"max":200000,"multiplier":1.0},{"min":200000,"max":null,"multiplier":3.0}]'::jsonb,
    updated_at = NOW()
WHERE model_id = 'muse-ember-1.0' AND group_id IS NULL AND context_tiers = '[]'::jsonb;

UPDATE model_prices
SET context_tiers = '[{"min":0,"max":272000,"multiplier":1.0},{"min":272000,"max":null,"multiplier":2.0}]'::jsonb,
    updated_at = NOW()
WHERE model_id = 'gpt-6-luna-decision' AND group_id IS NULL AND context_tiers = '[]'::jsonb;

DO $$
DECLARE
    missing_price int;
    missing_tier int;
BEGIN
    SELECT count(*) INTO missing_price
    FROM unnest(ARRAY['gemini-transcribe-1', 'gemini-3.8-flash-tts', 'gemini-3.8-flash-lite-tts']) AS v(model_id)
    WHERE NOT EXISTS (
        SELECT 1 FROM model_prices mp
        WHERE mp.model_id = v.model_id AND mp.group_id IS NULL AND mp.enabled
          AND (mp.input_price IS NOT NULL OR mp.output_price IS NOT NULL)
    );
    IF missing_price > 0 THEN
        RAISE EXCEPTION '% opencode audio models missing token price row — aborting', missing_price;
    END IF;

    SELECT count(*) INTO missing_tier
    FROM unnest(ARRAY['claude-haiku-5-5', 'muse-ember-1.0', 'gpt-6-luna-decision']) AS v(model_id)
    WHERE NOT EXISTS (
        SELECT 1 FROM model_prices mp
        WHERE mp.model_id = v.model_id AND mp.group_id IS NULL
          AND jsonb_array_length(mp.context_tiers) >= 2
    );
    IF missing_tier > 0 THEN
        RAISE EXCEPTION '% opencode tiered models missing context_tiers — aborting', missing_tier;
    END IF;
END $$;
