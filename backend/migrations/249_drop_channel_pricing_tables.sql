-- 249: 清理已退役的渠道模型定价表。
--
-- token 售价只读 model_prices（e562687ef），按次/图片售价同样由 model_prices 的
-- per_request_price / image_tiers 承担。channel_model_pricing 及其区间表、
-- 账号统计定价三表、2026-09-15 的手工备份表都已无任何读写方；
-- 它们只剩一个副作用：拦住模型注册表里不再使用的模型的删除。
--
-- 渠道实体本体（channels / channel_groups / 视图 / groups.sell_price_policy_id）在 250 清理。
-- 幂等：重复执行无副作用。

DROP TABLE IF EXISTS channel_pricing_intervals;
DROP TABLE IF EXISTS channel_model_pricing;
DROP TABLE IF EXISTS channel_account_stats_pricing_intervals;
DROP TABLE IF EXISTS channel_account_stats_model_pricing;
DROP TABLE IF EXISTS channel_account_stats_pricing_rules;
DROP TABLE IF EXISTS channel_model_pricing_bak_20260915;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'public'
          AND c.relkind IN ('r', 'p', 'S')
          AND c.relname IN (
              'channel_pricing_intervals',
              'channel_model_pricing',
              'channel_account_stats_pricing_intervals',
              'channel_account_stats_model_pricing',
              'channel_account_stats_pricing_rules',
              'channel_model_pricing_bak_20260915'
          )
    ) THEN
        RAISE EXCEPTION '249 channel pricing tables still present';
    END IF;
END $$;
