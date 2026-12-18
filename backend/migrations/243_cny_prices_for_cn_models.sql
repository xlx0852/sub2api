-- 243: 将 Kimi / GLM / DeepSeek 相关模型的价格口径统一为 CNY。
--
-- 目标：models.official_price 与所有默认售价行（group_id IS NULL, price_mode='official'）
-- 使用 CNY；有效售价列由 official_price * price_multiplier 同步重算，计费行为不变。
-- 价格口径：
--   * DeepSeek：官方原生 CNY 价保持不变；fast/ultra-fast 由 USD 按项目既有
--     7.0 汇率固化（0.6/2.4/0.012 -> 4.2/16.8/0.084，1.2/4.8/0.024 -> 8.4/33.6/0.168）。
--   * Kimi：K3/K3.1 Pro 使用官网人民币价（20/100/2/20、13/68/1.3/13 + priority）；
--     K2.7 Code / K2.6 使用官网人民币价（6.5/27/1.3、6.5/27/1.1）；已下线的 K2/K2.5
--     及兼容别名按同一官网价系或 7.0 汇率固化。
--   * GLM：国内官网 CNY 价（GLM-5.3 8/28/2、GLM-5.3-Flash 0.8/2.8/0.23、
--     GLM-5.3-FlashX 2/7/0.57、GLM-4.7 2/8/0.4 等）优先；z.ai USD 口径的转售/兼容
--     模型按 7.0 汇率固化。
--   * group 49 的 manual 行保持既有语义，不改写；仅把默认 official 行的币种和值同步。
--
-- 幂等：仅更新目标模型且只改默认 official 行；重复执行无副作用。

WITH cny_prices(id, input_price, output_price, cache_read_price, cache_write_price, input_price_priority, output_price_priority) AS (
    VALUES
        -- DeepSeek: 已为 CNY 的官方价保持；USD 变体按 7.0 固化
        ('deepseek-flash',               2e-06,   8e-06,   4e-08,  2e-06,   NULL,    NULL),
        ('deepseek-v4-flash',            2e-06,   8e-06,   4e-08,  2e-06,   NULL,    NULL),
        ('deepseek-v4-pro',              9e-06,   27e-06,  3e-07,  9e-06,   NULL,    NULL),
        ('deepseek-v4.1-flash',          2e-06,   8e-06,   4e-08,  2e-06,   NULL,    NULL),
        ('deepseek-v4.1-flash-1017',     2e-06,   8e-06,   4e-08,  2e-06,   NULL,    NULL),
        ('deepseek-v4.1-flash-fast',     4.2e-06, 16.8e-06, 8.4e-08, NULL,   NULL,    NULL),
        ('deepseek-v4.1-flash-ultra-fast', 8.4e-06, 33.6e-06, 1.68e-07, NULL, NULL,    NULL),

        -- GLM: 国内官网 CNY 价优先；无原生 CNY 的兼容/转售模型按 7.0 固化
        -- GLM-4.5/4.6 官方国内价（2025 发布页）：2 / 8 / 0.4 per MTok。
        ('glm-4-32b-0414-128k',          0.1e-06,  0.1e-06,  NULL,    NULL,    NULL,    NULL),
        ('glm-4.5',                      2e-06,    8e-06,    0.4e-06, NULL,    NULL,    NULL),
        ('glm-4.5-air',                  0.8e-06,  2e-06,    0.16e-06,NULL,    NULL,    NULL),
        ('glm-4.5-airx',                 1.2e-06,  8e-06,    0.24e-06,NULL,    NULL,    NULL),
        ('glm-4.5-flash',                0,        0,        NULL,    NULL,    NULL,    NULL),
        ('glm-4.5-x',                    4e-06,    16e-06,   0.8e-06, NULL,    NULL,    NULL),
        ('glm-4.6',                      2e-06,    8e-06,    0.4e-06, NULL,    NULL,    NULL),
        ('glm-4.7',                      2e-06,    8e-06,    0.4e-06, NULL,    NULL,    NULL),
        ('glm-4.7-flash',                0,        0,        NULL,    NULL,    NULL,    NULL),
        ('glm-4.7-flashx',               0.5e-06,  3e-06,    0.1e-06, NULL,    NULL,    NULL),
        ('glm-5',                        4e-06,    18e-06,   1e-06,   NULL,    NULL,    NULL),
        ('glm-5-turbo',                  5e-06,    22e-06,   1.2e-06, NULL,    NULL,    NULL),
        ('glm-5.1',                      6e-06,    24e-06,   1.3e-06, NULL,    NULL,    NULL),
        ('glm-5.3',                      8e-06,    28e-06,   2e-06,   NULL,    NULL,    NULL),
        ('glm-5.3-abliterated',          7e-06,    14e-06,   1.05e-06,7e-06,   NULL,    NULL),
        ('glm-5.3-flash',                0.8e-06,  2.8e-06,  0.23e-06,NULL,    NULL,    NULL),
        ('glm-5.3-flash-abliterated',    0.84e-06, 3.5e-06,  0.28e-06,0.84e-06,NULL,   NULL),
        ('glm-5.3-flashx',               2e-06,    7e-06,    0.57e-06,NULL,    NULL,    NULL),

        -- Kimi: 官网 CNY 价；已下线的 K2 系列按同一价系或 7.0 固化
        ('k3',                           20e-06,   100e-06,  2e-06,   20e-06,  NULL,    NULL),
        ('k3-256k',                      20e-06,   100e-06,  2e-06,   20e-06,  NULL,    NULL),
        ('kimi-for-coding',              6.5e-06,  27e-06,   1.3e-06, 6.5e-06, NULL,    NULL),
        ('kimi-for-coding-highspeed',    13e-06,   54e-06,   2.6e-06, 13e-06,  NULL,    NULL),
        ('kimi-k2',                      4e-06,    16e-06,   1e-06,  NULL,    NULL,    NULL),
        ('kimi-k2-thinking',             4e-06,    16e-06,   1e-06,  NULL,    NULL,    NULL),
        ('kimi-k2.5',                    4e-06,    21e-06,   0.7e-06, NULL,    NULL,    NULL),
        ('kimi-k2.6',                    6.5e-06,  27e-06,   1.1e-06, NULL,    NULL,    NULL),
        ('kimi-k3',                      20e-06,   100e-06,  2e-06,   20e-06,  NULL,    NULL),
        ('kimi-k3.1-pro',                13e-06,   68e-06,   1.3e-06, 13e-06,  26e-06,  136e-06)
)
UPDATE models m
SET official_price = jsonb_strip_nulls(jsonb_build_object(
        'billing_mode', COALESCE(NULLIF(m.official_price->>'billing_mode', ''), 'token'),
        'currency', 'CNY',
        'input_price', c.input_price,
        'output_price', c.output_price,
        'cache_read_price', c.cache_read_price,
        'cache_write_price', c.cache_write_price,
        'input_price_priority', c.input_price_priority,
        'output_price_priority', c.output_price_priority
    )),
    updated_at = NOW()
FROM cny_prices c
WHERE m.id = c.id
  AND m.official_price <> '{}'::jsonb
  AND (
        COALESCE(m.official_price->>'currency', '') IS DISTINCT FROM 'CNY'
        OR NULLIF(m.official_price->>'input_price', '')::numeric IS DISTINCT FROM c.input_price
        OR NULLIF(m.official_price->>'output_price', '')::numeric IS DISTINCT FROM c.output_price
        OR NULLIF(m.official_price->>'cache_read_price', '')::numeric IS DISTINCT FROM c.cache_read_price
        OR NULLIF(m.official_price->>'cache_write_price', '')::numeric IS DISTINCT FROM c.cache_write_price
        OR NULLIF(m.official_price->>'input_price_priority', '')::numeric IS DISTINCT FROM c.input_price_priority
        OR NULLIF(m.official_price->>'output_price_priority', '')::numeric IS DISTINCT FROM c.output_price_priority
  );

-- 默认 official 行同步币种与有效售价列（有效价 = 官方价 × price_multiplier）；
-- 手动分组行不动，官方价为空的行也不动以保持与 official_price 同步。
WITH cny_prices(id, input_price, output_price, cache_read_price, cache_write_price, input_price_priority, output_price_priority) AS (
    VALUES
        -- DeepSeek: 已为 CNY 的官方价保持；USD 变体按 7.0 固化
        ('deepseek-flash',               2e-06,   8e-06,   4e-08,  2e-06,   NULL,    NULL),
        ('deepseek-v4-flash',            2e-06,   8e-06,   4e-08,  2e-06,   NULL,    NULL),
        ('deepseek-v4-pro',              9e-06,   27e-06,  3e-07,  9e-06,   NULL,    NULL),
        ('deepseek-v4.1-flash',          2e-06,   8e-06,   4e-08,  2e-06,   NULL,    NULL),
        ('deepseek-v4.1-flash-1017',     2e-06,   8e-06,   4e-08,  2e-06,   NULL,    NULL),
        ('deepseek-v4.1-flash-fast',     4.2e-06, 16.8e-06, 8.4e-08, NULL,   NULL,    NULL),
        ('deepseek-v4.1-flash-ultra-fast', 8.4e-06, 33.6e-06, 1.68e-07, NULL, NULL,    NULL),

        -- GLM: 国内官网 CNY 价优先；无原生 CNY 的兼容/转售模型按 7.0 固化
        -- GLM-4.5/4.6 官方国内价（2025 发布页）：2 / 8 / 0.4 per MTok。
        ('glm-4-32b-0414-128k',          0.1e-06,  0.1e-06,  NULL,    NULL,    NULL,    NULL),
        ('glm-4.5',                      2e-06,    8e-06,    0.4e-06, NULL,    NULL,    NULL),
        ('glm-4.5-air',                  0.8e-06,  2e-06,    0.16e-06,NULL,    NULL,    NULL),
        ('glm-4.5-airx',                 1.2e-06,  8e-06,    0.24e-06,NULL,    NULL,    NULL),
        ('glm-4.5-flash',                0,        0,        NULL,    NULL,    NULL,    NULL),
        ('glm-4.5-x',                    4e-06,    16e-06,   0.8e-06, NULL,    NULL,    NULL),
        ('glm-4.6',                      2e-06,    8e-06,    0.4e-06, NULL,    NULL,    NULL),
        ('glm-4.7',                      2e-06,    8e-06,    0.4e-06, NULL,    NULL,    NULL),
        ('glm-4.7-flash',                0,        0,        NULL,    NULL,    NULL,    NULL),
        ('glm-4.7-flashx',               0.5e-06,  3e-06,    0.1e-06, NULL,    NULL,    NULL),
        ('glm-5',                        4e-06,    18e-06,   1e-06,   NULL,    NULL,    NULL),
        ('glm-5-turbo',                  5e-06,    22e-06,   1.2e-06, NULL,    NULL,    NULL),
        ('glm-5.1',                      6e-06,    24e-06,   1.3e-06, NULL,    NULL,    NULL),
        ('glm-5.3',                      8e-06,    28e-06,   2e-06,   NULL,    NULL,    NULL),
        ('glm-5.3-abliterated',          7e-06,    14e-06,   1.05e-06,7e-06,   NULL,    NULL),
        ('glm-5.3-flash',                0.8e-06,  2.8e-06,  0.23e-06,NULL,    NULL,    NULL),
        ('glm-5.3-flash-abliterated',    0.84e-06, 3.5e-06,  0.28e-06,0.84e-06,NULL,   NULL),
        ('glm-5.3-flashx',               2e-06,    7e-06,    0.57e-06,NULL,    NULL,    NULL),

        -- Kimi: 官网 CNY 价；已下线的 K2 系列按同一价系或 7.0 固化
        ('k3',                           20e-06,   100e-06,  2e-06,   20e-06,  NULL,    NULL),
        ('k3-256k',                      20e-06,   100e-06,  2e-06,   20e-06,  NULL,    NULL),
        ('kimi-for-coding',              6.5e-06,  27e-06,   1.3e-06, 6.5e-06, NULL,    NULL),
        ('kimi-for-coding-highspeed',    13e-06,   54e-06,   2.6e-06, 13e-06,  NULL,    NULL),
        ('kimi-k2',                      4e-06,    16e-06,   1e-06,  NULL,    NULL,    NULL),
        ('kimi-k2-thinking',             4e-06,    16e-06,   1e-06,  NULL,    NULL,    NULL),
        ('kimi-k2.5',                    4e-06,    21e-06,   0.7e-06, NULL,    NULL,    NULL),
        ('kimi-k2.6',                    6.5e-06,  27e-06,   1.1e-06, NULL,    NULL,    NULL),
        ('kimi-k3',                      20e-06,   100e-06,  2e-06,   20e-06,  NULL,    NULL),
        ('kimi-k3.1-pro',                13e-06,   68e-06,   1.3e-06, 13e-06,  26e-06,  136e-06)
)
UPDATE model_prices p
SET currency = 'CNY',
    input_price = c.input_price * p.price_multiplier,
    output_price = c.output_price * p.price_multiplier,
    cache_read_price = c.cache_read_price * p.price_multiplier,
    cache_write_price = c.cache_write_price * p.price_multiplier,
    input_price_priority = c.input_price_priority * p.price_multiplier,
    output_price_priority = c.output_price_priority * p.price_multiplier,
    version = p.version + 1,
    updated_at = NOW()
FROM cny_prices c
WHERE p.model_id = c.id
  AND p.group_id IS NULL
  AND p.price_mode = 'official'
  AND EXISTS (
      SELECT 1 FROM models m
      WHERE m.id = p.model_id AND m.official_price <> '{}'::jsonb
  )
  AND (
        p.currency IS DISTINCT FROM 'CNY'
        OR p.input_price IS DISTINCT FROM c.input_price * p.price_multiplier
        OR p.output_price IS DISTINCT FROM c.output_price * p.price_multiplier
        OR p.cache_read_price IS DISTINCT FROM c.cache_read_price * p.price_multiplier
        OR p.cache_write_price IS DISTINCT FROM c.cache_write_price * p.price_multiplier
        OR p.input_price_priority IS DISTINCT FROM c.input_price_priority * p.price_multiplier
        OR p.output_price_priority IS DISTINCT FROM c.output_price_priority * p.price_multiplier
  );

-- 一致性断言：目标官方价和默认 official 行必须为 CNY，且价格值同步。
DO $$
DECLARE
    bad_official int;
    bad_price int;
BEGIN
    WITH cny_prices(id, input_price, output_price, cache_read_price, cache_write_price, input_price_priority, output_price_priority) AS (
        VALUES
            -- DeepSeek: 已为 CNY 的官方价保持；USD 变体按 7.0 固化
            ('deepseek-flash',               2e-06,   8e-06,   4e-08,  2e-06,   NULL,    NULL),
            ('deepseek-v4-flash',            2e-06,   8e-06,   4e-08,  2e-06,   NULL,    NULL),
            ('deepseek-v4-pro',              9e-06,   27e-06,  3e-07,  9e-06,   NULL,    NULL),
            ('deepseek-v4.1-flash',          2e-06,   8e-06,   4e-08,  2e-06,   NULL,    NULL),
            ('deepseek-v4.1-flash-1017',     2e-06,   8e-06,   4e-08,  2e-06,   NULL,    NULL),
            ('deepseek-v4.1-flash-fast',     4.2e-06, 16.8e-06, 8.4e-08, NULL,   NULL,    NULL),
            ('deepseek-v4.1-flash-ultra-fast', 8.4e-06, 33.6e-06, 1.68e-07, NULL, NULL,    NULL),
    
            -- GLM: 国内官网 CNY 价优先；无原生 CNY 的兼容/转售模型按 7.0 固化
            -- GLM-4.5/4.6 官方国内价（2025 发布页）：2 / 8 / 0.4 per MTok。
            ('glm-4-32b-0414-128k',          0.1e-06,  0.1e-06,  NULL,    NULL,    NULL,    NULL),
            ('glm-4.5',                      2e-06,    8e-06,    0.4e-06, NULL,    NULL,    NULL),
            ('glm-4.5-air',                  0.8e-06,  2e-06,    0.16e-06,NULL,    NULL,    NULL),
            ('glm-4.5-airx',                 1.2e-06,  8e-06,    0.24e-06,NULL,    NULL,    NULL),
            ('glm-4.5-flash',                0,        0,        NULL,    NULL,    NULL,    NULL),
            ('glm-4.5-x',                    4e-06,    16e-06,   0.8e-06, NULL,    NULL,    NULL),
            ('glm-4.6',                      2e-06,    8e-06,    0.4e-06, NULL,    NULL,    NULL),
            ('glm-4.7',                      2e-06,    8e-06,    0.4e-06, NULL,    NULL,    NULL),
            ('glm-4.7-flash',                0,        0,        NULL,    NULL,    NULL,    NULL),
            ('glm-4.7-flashx',               0.5e-06,  3e-06,    0.1e-06, NULL,    NULL,    NULL),
            ('glm-5',                        4e-06,    18e-06,   1e-06,   NULL,    NULL,    NULL),
            ('glm-5-turbo',                  5e-06,    22e-06,   1.2e-06, NULL,    NULL,    NULL),
            ('glm-5.1',                      6e-06,    24e-06,   1.3e-06, NULL,    NULL,    NULL),
            ('glm-5.3',                      8e-06,    28e-06,   2e-06,   NULL,    NULL,    NULL),
            ('glm-5.3-abliterated',          7e-06,    14e-06,   1.05e-06,7e-06,   NULL,    NULL),
            ('glm-5.3-flash',                0.8e-06,  2.8e-06,  0.23e-06,NULL,    NULL,    NULL),
            ('glm-5.3-flash-abliterated',    0.84e-06, 3.5e-06,  0.28e-06,0.84e-06,NULL,   NULL),
            ('glm-5.3-flashx',               2e-06,    7e-06,    0.57e-06,NULL,    NULL,    NULL),
    
            -- Kimi: 官网 CNY 价；已下线的 K2 系列按同一价系或 7.0 固化
            ('k3',                           20e-06,   100e-06,  2e-06,   20e-06,  NULL,    NULL),
            ('k3-256k',                      20e-06,   100e-06,  2e-06,   20e-06,  NULL,    NULL),
            ('kimi-for-coding',              6.5e-06,  27e-06,   1.3e-06, 6.5e-06, NULL,    NULL),
            ('kimi-for-coding-highspeed',    13e-06,   54e-06,   2.6e-06, 13e-06,  NULL,    NULL),
            ('kimi-k2',                      4e-06,    16e-06,   1e-06,  NULL,    NULL,    NULL),
            ('kimi-k2-thinking',             4e-06,    16e-06,   1e-06,  NULL,    NULL,    NULL),
            ('kimi-k2.5',                    4e-06,    21e-06,   0.7e-06, NULL,    NULL,    NULL),
            ('kimi-k2.6',                    6.5e-06,  27e-06,   1.1e-06, NULL,    NULL,    NULL),
            ('kimi-k3',                      20e-06,   100e-06,  2e-06,   20e-06,  NULL,    NULL),
            ('kimi-k3.1-pro',                13e-06,   68e-06,   1.3e-06, 13e-06,  26e-06,  136e-06)
    )
    SELECT
        (SELECT count(*) FROM models m
          JOIN cny_prices c ON c.id = m.id
          WHERE m.official_price <> '{}'::jsonb
            AND (COALESCE(m.official_price->>'currency', '') <> 'CNY'
                 OR NULLIF(m.official_price->>'input_price', '')::numeric IS DISTINCT FROM c.input_price
                 OR NULLIF(m.official_price->>'output_price', '')::numeric IS DISTINCT FROM c.output_price
                 OR NULLIF(m.official_price->>'cache_read_price', '')::numeric IS DISTINCT FROM c.cache_read_price
                 OR NULLIF(m.official_price->>'cache_write_price', '')::numeric IS DISTINCT FROM c.cache_write_price)),
        (SELECT count(*) FROM model_prices p
          JOIN models m ON m.id = p.model_id
          JOIN cny_prices c ON c.id = p.model_id
          WHERE p.group_id IS NULL
            AND p.price_mode = 'official'
            AND m.official_price <> '{}'::jsonb
            AND (p.currency <> 'CNY'
                 OR p.input_price IS DISTINCT FROM c.input_price * p.price_multiplier
                 OR p.output_price IS DISTINCT FROM c.output_price * p.price_multiplier
                 OR p.cache_read_price IS DISTINCT FROM c.cache_read_price * p.price_multiplier
                 OR p.cache_write_price IS DISTINCT FROM c.cache_write_price * p.price_multiplier))
    INTO bad_official, bad_price;

    IF bad_official > 0 THEN
        RAISE EXCEPTION '% target models still have non-CNY or unsynchronized official_price — aborting', bad_official;
    END IF;
    IF bad_price > 0 THEN
        RAISE EXCEPTION '% target official price rows are not synchronized with CNY official_price — aborting', bad_price;
    END IF;
END $$;
