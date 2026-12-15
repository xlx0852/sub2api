-- 223: 登记 OpenAI GPT-6.2 Astra / GPT-6.2 Sol / GPT-6.1 Terra 及其平台默认价。
-- 官方价（USD / 1M tokens，短上下文 ≤272K；>272K 整单 input×2 / output×1.5）：
--   gpt-6.2-astra  8.00 / 0.40 / 10.00 / 40.00
--   gpt-6.2-sol    2.00 / 0.10 /  2.50 / 10.00
--   gpt-6.1-terra  1.00 / 0.05 /  1.25 /  5.00
-- Fast（service_tier=priority）为标准价 2 倍，落在 *_price_priority 列。
-- 长上下文倍率不落行：由 applyModelSpecificPricingPolicy 按 GPT-6 家族统一补。
-- 幂等：INSERT ON CONFLICT DO NOTHING；末尾断言新行价格非全空。

INSERT INTO models (id, platform, display_name, family, owned_by, context_window, max_context_window, media, is_reasoning, enabled, retired, is_default_chat, is_default_test, upstream_id, notes) VALUES ('gpt-6.2-astra', 'openai', 'GPT-6.2 Astra', '', 'openai', NULL, NULL, '{"image_input": true}'::jsonb, False, TRUE, FALSE, False, False, '', '') ON CONFLICT (id) DO NOTHING;
INSERT INTO models (id, platform, display_name, family, owned_by, context_window, max_context_window, media, is_reasoning, enabled, retired, is_default_chat, is_default_test, upstream_id, notes) VALUES ('gpt-6.2-sol', 'openai', 'GPT-6.2 Sol', '', 'openai', NULL, NULL, '{"image_input": true}'::jsonb, False, TRUE, FALSE, False, False, '', '') ON CONFLICT (id) DO NOTHING;
INSERT INTO models (id, platform, display_name, family, owned_by, context_window, max_context_window, media, is_reasoning, enabled, retired, is_default_chat, is_default_test, upstream_id, notes) VALUES ('gpt-6.1-terra', 'openai', 'GPT-6.1 Terra', '', 'openai', NULL, NULL, '{"image_input": true}'::jsonb, False, TRUE, FALSE, False, False, '', '') ON CONFLICT (id) DO NOTHING;

INSERT INTO model_prices (model_id, group_id, billing_mode, currency, fx_mode, input_price, output_price, cache_write_price, cache_read_price, input_price_priority, output_price_priority, image_output_price) VALUES ('gpt-6.2-astra', NULL, 'token', 'USD', 'manual', 8e-06, 4e-05, 1e-05, 4e-07, 1.6e-05, 8e-05, NULL) ON CONFLICT (model_id) WHERE group_id IS NULL DO NOTHING;
INSERT INTO model_prices (model_id, group_id, billing_mode, currency, fx_mode, input_price, output_price, cache_write_price, cache_read_price, input_price_priority, output_price_priority, image_output_price) VALUES ('gpt-6.2-sol', NULL, 'token', 'USD', 'manual', 2e-06, 1e-05, 2.5e-06, 1e-07, 4e-06, 2e-05, NULL) ON CONFLICT (model_id) WHERE group_id IS NULL DO NOTHING;
INSERT INTO model_prices (model_id, group_id, billing_mode, currency, fx_mode, input_price, output_price, cache_write_price, cache_read_price, input_price_priority, output_price_priority, image_output_price) VALUES ('gpt-6.1-terra', NULL, 'token', 'USD', 'manual', 1e-06, 5e-06, 1.25e-06, 5e-08, 2e-06, 1e-05, NULL) ON CONFLICT (model_id) WHERE group_id IS NULL DO NOTHING;

-- 一致性断言：三个新模型必须已登记，且默认价行不能是"存在但没有任何价"。
DO $$
DECLARE
    missing int;
    empty int;
BEGIN
    SELECT count(*) INTO missing
    FROM (VALUES ('gpt-6.2-astra'), ('gpt-6.2-sol'), ('gpt-6.1-terra')) AS v(model_id)
    LEFT JOIN models m ON m.id = v.model_id
    WHERE m.id IS NULL;
    IF missing > 0 THEN
        RAISE EXCEPTION '% GPT-6 models missing from models — aborting', missing;
    END IF;

    SELECT count(*) INTO empty
    FROM model_prices mp
    JOIN (VALUES ('gpt-6.2-astra'), ('gpt-6.2-sol'), ('gpt-6.1-terra')) AS v(model_id) ON v.model_id = mp.model_id
    WHERE mp.group_id IS NULL
      AND mp.input_price IS NULL AND mp.output_price IS NULL
      AND mp.cache_read_price IS NULL AND mp.cache_write_price IS NULL
      AND mp.per_request_price IS NULL AND mp.image_tiers = '[]'::jsonb;
    IF empty > 0 THEN
        RAISE EXCEPTION '% GPT-6 default price rows have no price at all — aborting', empty;
    END IF;
END $$;
