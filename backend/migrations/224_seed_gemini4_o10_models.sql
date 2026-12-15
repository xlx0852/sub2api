-- 224: 登记 o10.top 上架并实测可用的 Gemini 4 模型（carbon / hydrogen / neon 三族）。
--
-- 背景：上游 o10.top 已把 gemini-4-argon 系列与 gemini-3.5-flash / gemini-3.1-* 全部下架，
-- 目录里只剩 gemini-4 carbon/hydrogen/neon 与列在目录但实际 404 的 gemini-3.8-flash。
-- 线上分组 51「Gemini o10」仍配着 argon 系，真实流量打 gemini-4-neon 时因无模型/无价
-- 而全部失败（7 天 267 次，0 计费）。本迁移补齐实测返回 200 的 17 个型号。
--
-- 定价：官方口径未公布，暂按既有 gemini-4-argon 同价（$2/Mtok 输入、$12/Mtok 输出、
-- $0.2/Mtok 缓存读）统一落行，后续可依 o10 账单校正。列为 TODO 而非静默定价。
--
-- 幂等：INSERT ON CONFLICT DO NOTHING；末尾断言新行价格非全空。

INSERT INTO models (id, platform, display_name, family, owned_by, context_window, max_context_window, media, is_reasoning, enabled, retired, is_default_chat, is_default_test, upstream_id, notes)
VALUES
  ('gemini-4-carbon', 'gemini', 'Gemini 4 Carbon', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-carbon', ''),
  ('gemini-4-carbon-low', 'gemini', 'Gemini 4 Carbon Low', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-carbon-low', ''),
  ('gemini-4-carbon-medium', 'gemini', 'Gemini 4 Carbon Medium', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-carbon-medium', ''),
  ('gemini-4-carbon-high', 'gemini', 'Gemini 4 Carbon High', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-carbon-high', ''),
  ('gemini-4-hydrogen', 'gemini', 'Gemini 4 Hydrogen', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-hydrogen', ''),
  ('gemini-4-hydrogen-low', 'gemini', 'Gemini 4 Hydrogen Low', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-hydrogen-low', ''),
  ('gemini-4-hydrogen-medium', 'gemini', 'Gemini 4 Hydrogen Medium', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-hydrogen-medium', ''),
  ('gemini-4-hydrogen-high', 'gemini', 'Gemini 4 Hydrogen High', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-hydrogen-high', ''),
  ('gemini-4-hydrogen-xhigh', 'gemini', 'Gemini 4 Hydrogen Xhigh', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-hydrogen-xhigh', ''),
  ('gemini-4-hydrogen-sonar', 'gemini', 'Gemini 4 Hydrogen Sonar', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-hydrogen-sonar', ''),
  ('gemini-4-hydrogen-tiered-high', 'gemini', 'Gemini 4 Hydrogen Tiered High', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-hydrogen-tiered-high', ''),
  ('gemini-4-hydrogen-tiered-xhigh', 'gemini', 'Gemini 4 Hydrogen Tiered Xhigh', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-hydrogen-tiered-xhigh', ''),
  ('gemini-4-neon', 'gemini', 'Gemini 4 Neon', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-neon', ''),
  ('gemini-4-neon-low', 'gemini', 'Gemini 4 Neon Low', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-neon-low', ''),
  ('gemini-4-neon-medium', 'gemini', 'Gemini 4 Neon Medium', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-neon-medium', ''),
  ('gemini-4-neon-high', 'gemini', 'Gemini 4 Neon High', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-neon-high', ''),
  ('gemini-4-neon-xhigh', 'gemini', 'Gemini 4 Neon Xhigh', '', 'google', NULL, NULL, '{}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'gemini-4-neon-xhigh', '')
ON CONFLICT (id) DO NOTHING;

-- 定价：与 gemini-4-argon 同价（$2 / $12 / $0.2 per MTok）。
INSERT INTO model_prices (model_id, group_id, billing_mode, currency, fx_mode, input_price, output_price, cache_write_price, cache_read_price, input_price_priority, output_price_priority, image_output_price)
VALUES
  ('gemini-4-carbon', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-carbon-low', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-carbon-medium', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-carbon-high', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-hydrogen', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-hydrogen-low', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-hydrogen-medium', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-hydrogen-high', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-hydrogen-xhigh', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-hydrogen-sonar', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-hydrogen-tiered-high', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-hydrogen-tiered-xhigh', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-neon', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-neon-low', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-neon-medium', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-neon-high', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL),
  ('gemini-4-neon-xhigh', NULL, 'token', 'USD', 'manual', 2e-06, 1.2e-05, NULL, 2e-07, NULL, NULL, NULL)
ON CONFLICT (model_id) WHERE group_id IS NULL DO NOTHING;

-- 一致性断言：17 个模型必须已登记，且默认价行不能是"存在但没有任何价"。
DO $$
DECLARE
    missing int;
    empty int;
BEGIN
    SELECT count(*) INTO missing
    FROM (VALUES
        ('gemini-4-carbon'), ('gemini-4-carbon-low'), ('gemini-4-carbon-medium'), ('gemini-4-carbon-high'),
        ('gemini-4-hydrogen'), ('gemini-4-hydrogen-low'), ('gemini-4-hydrogen-medium'), ('gemini-4-hydrogen-high'),
        ('gemini-4-hydrogen-xhigh'), ('gemini-4-hydrogen-sonar'), ('gemini-4-hydrogen-tiered-high'),
        ('gemini-4-hydrogen-tiered-xhigh'), ('gemini-4-neon'), ('gemini-4-neon-low'), ('gemini-4-neon-medium'),
        ('gemini-4-neon-high'), ('gemini-4-neon-xhigh')
    ) AS v(model_id)
    LEFT JOIN models m ON m.id = v.model_id
    WHERE m.id IS NULL;
    IF missing > 0 THEN
        RAISE EXCEPTION '% gemini-4 models missing from models — aborting', missing;
    END IF;

    SELECT count(*) INTO empty
    FROM model_prices mp
    WHERE mp.model_id LIKE 'gemini-4-%'
      AND mp.group_id IS NULL
      AND mp.input_price IS NULL AND mp.output_price IS NULL
      AND mp.cache_read_price IS NULL AND mp.cache_write_price IS NULL
      AND mp.per_request_price IS NULL AND mp.image_tiers = '[]'::jsonb;
    IF empty > 0 THEN
        RAISE EXCEPTION '% gemini-4 default price rows have no price at all — aborting', empty;
    END IF;
END $$;
