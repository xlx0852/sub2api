-- 238: 模型官方价 + 卖价来源显式化。
--
-- 目标：模型库(models)维护厂商官方价；model_prices 每行只表达「卖价」，
-- 并显式声明来源：official（官方价 × 倍率）或 manual（手动固定价）。
-- 有效售价仍写入 model_prices 现有价格列，计费路径不变。
--
-- 回填策略（保持切换前后客户扣费完全一致）：
--   1. models.official_price 从每个模型的默认售价行（group_id IS NULL）复制；
--   2. 默认售价行改为 price_mode='official', price_multiplier=1（卖价 = 官方价 × 1）；
--   3. 分组专属行保持 manual 语义；旧的 fx_auto 行按原成本基公式把派生值固化到
--      价格列并切回 manual，避免运行时再依赖成本基。
-- 纯增量，幂等：ADD COLUMN IF NOT EXISTS / 条件 UPDATE。

ALTER TABLE models
    ADD COLUMN IF NOT EXISTS official_price JSONB NOT NULL DEFAULT '{}'::JSONB;

ALTER TABLE model_prices
    ADD COLUMN IF NOT EXISTS price_mode VARCHAR(16) NOT NULL DEFAULT 'manual',
    ADD COLUMN IF NOT EXISTS price_multiplier NUMERIC(12, 6) NOT NULL DEFAULT 1;

DO $$
BEGIN
    ALTER TABLE model_prices
        ADD CONSTRAINT model_prices_price_mode_check
        CHECK (price_mode IN ('official', 'manual'));
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

DO $$
BEGIN
    ALTER TABLE model_prices
        ADD CONSTRAINT model_prices_price_multiplier_check
        CHECK (price_multiplier > 0);
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

-- 1) 旧 fx_auto 行：用成本基 × 汇率 × (1+加价) 把当前生效价格固化到价格列，切回 manual。
--    只处理能解得开成本基（USD 且有有效汇率）的行；其余保持原样不动。
UPDATE model_prices p
SET input_price = CASE
        WHEN c.input_per_mtok IS NOT NULL THEN
            ROUND(c.input_per_mtok * (1 - c.discount_pct / 100) * p.fx_rate * (1 + p.markup_pct / 100) / 1000000, 12)
        ELSE p.input_price
    END,
    output_price = CASE
        WHEN c.output_per_mtok IS NOT NULL THEN
            ROUND(c.output_per_mtok * (1 - c.discount_pct / 100) * p.fx_rate * (1 + p.markup_pct / 100) / 1000000, 12)
        ELSE p.output_price
    END,
    cache_read_price = CASE
        WHEN c.cached_per_mtok IS NOT NULL AND c.cached_per_mtok > 0 THEN
            ROUND(c.cached_per_mtok * (1 - c.discount_pct / 100) * p.fx_rate * (1 + p.markup_pct / 100) / 1000000, 12)
        ELSE p.cache_read_price
    END,
    cache_write_price = CASE
        WHEN COALESCE(c.cache_write_per_mtok, 0) > 0 THEN
            ROUND(c.cache_write_per_mtok * (1 - c.discount_pct / 100) * p.fx_rate * (1 + p.markup_pct / 100) / 1000000, 12)
        ELSE p.cache_write_price
    END,
    input_price_priority = NULL,
    output_price_priority = NULL,
    fx_mode = 'manual'
FROM price_costs c
WHERE p.cost_id = c.id
  AND p.fx_mode = 'fx_auto'
  AND c.currency = 'USD'
  AND p.fx_rate IS NOT NULL
  AND p.fx_rate > 0;

-- 2) 默认售价行 → 官方价字段（每个模型最多一条默认行）。
UPDATE models m
SET official_price = jsonb_strip_nulls(jsonb_build_object(
        'billing_mode', COALESCE(NULLIF(p.billing_mode, ''), 'token'),
        'currency', COALESCE(NULLIF(p.currency, ''), 'USD'),
        'input_price', p.input_price,
        'output_price', p.output_price,
        'cache_write_price', p.cache_write_price,
        'cache_read_price', p.cache_read_price,
        'input_price_priority', p.input_price_priority,
        'output_price_priority', p.output_price_priority,
        'image_output_price', p.image_output_price,
        'per_request_price', p.per_request_price
    ))
FROM model_prices p
WHERE p.model_id = m.id
  AND p.group_id IS NULL
  AND m.official_price = '{}'::jsonb
  AND (p.input_price IS NOT NULL OR p.output_price IS NOT NULL
       OR p.cache_write_price IS NOT NULL OR p.cache_read_price IS NOT NULL
       OR p.input_price_priority IS NOT NULL OR p.output_price_priority IS NOT NULL
       OR p.image_output_price IS NOT NULL OR p.per_request_price IS NOT NULL);

-- 3) 默认售价行改为「官方价 × 1」；分组行维持 manual。
--    没有可用官方价的默认行（全部价格列为空）不升级为 official，避免空官方价。
UPDATE model_prices p
SET price_mode = 'official', price_multiplier = 1
WHERE p.group_id IS NULL
  AND EXISTS (
      SELECT 1 FROM models m
      WHERE m.id = p.model_id AND m.official_price <> '{}'::jsonb
  );

-- 一致性断言：所有 official 行必须能在 models.official_price 找到非空官方价。
DO $$
DECLARE
    missing int;
BEGIN
    SELECT count(*) INTO missing
    FROM model_prices p
    JOIN models m ON m.id = p.model_id
    WHERE p.price_mode = 'official'
      AND m.official_price = '{}'::jsonb;
    IF missing > 0 THEN
        RAISE EXCEPTION 'official price backfill assertion failed: % official price rows have no model official_price', missing;
    END IF;
END $$;
