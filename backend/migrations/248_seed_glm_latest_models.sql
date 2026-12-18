-- 248: 补录智谱 GLM 最新在售模型（5.4 旗舰及同代 5.x 文本模型）。
--
-- 背景：生产 models 表里 GLM 只登记了 5.3 一代（glm-5.3 / glm-5.3-flash / glm-5.3-flashx
-- 与两条 abliterated 兼容行）。智谱 2026-11-23 发布的 GLM-5.4（Loop Transformer 旗舰、
-- 1M 上下文、128K 输出、图片/视频/文件/文本多模态输入）以及在售的 glm-5.2 / glm-5.1 /
-- glm-5.3-flashx-legal 都没有模型行。分组 34「国模集合」的账号 #81 model_mapping 已经
-- 映射 glm-5.4 / glm-5.2 / glm-5.1：这些模型会进入分组可用模型清单，却因为注册表无行
-- 而无定价——按现行语义会被按 0 元结算，后台模型库也看不到它们。
--
-- 口径：
--   * 身份与能力：官方文档 docs.bigmodel.cn（模型概览 / GLM-5.4 页，2026-12-19 抓取）
--     与 models.dev（zai / zhipuai / opencode-go）对齐；5.4 登记多模态输入（image + video），
--     其余文本模型 media 留空；
--   * 上下文：5.4 / 5.3-FlashX-Legal / 5.2 为 1M；5.1 为 202752；
--   * 思考档位：沿用 240/244 的 GLM 家族口径 ["low","high","xhigh","max"]，默认 high；
--   * 官方价：国内官网 CNY 价（元 / 百万 Tokens）——
--       glm-5.4               8 / 28 / 缓存命中 2（缓存存储限时免费，cache_write 留空）
--       glm-5.3-flashx-legal  2 / 7 / 0.57
--       glm-5.2               8 / 28 / 2
--       glm-5.1               取短上下文档 6 / 24 / 1.3（≥32K 的 8 / 28 / 2 长上下文档
--                             与 243 口径一致，不落 context_tiers）
--     默认售价行 price_mode='official' × 1，有效售价 = 官方价；
--   * 幂等：models / model_prices 均 ON CONFLICT DO NOTHING；元数据与官方价只补空值；
--     同时把 GLM 家族里已有档位却 is_reasoning=false 的旧行置 true（240/244 遗留）。
-- 不改动账号 model_mapping、分组与别名；重复执行无副作用。

-- 1) 模型行（含官方价与思考档位；已存在的行不动）
INSERT INTO models (id, platform, display_name, family, owned_by, context_window, max_context_window,
                    media, is_reasoning, enabled, retired, is_default_chat, is_default_test, upstream_id,
                    notes, official_price, supported_reasoning_levels, default_reasoning_level)
VALUES
    ('glm-5.4', 'glm', 'GLM-5.4', 'glm', 'zhipuai', 1000000, 1000000,
     '{"image": true, "video": true}'::jsonb, TRUE, TRUE, FALSE, FALSE, FALSE, '',
     'zhipu official; priced per docs.bigmodel.cn 2026-12-19',
     '{"billing_mode": "token", "currency": "CNY", "input_price": 0.000008, "output_price": 0.000028, "cache_read_price": 0.000002}'::jsonb,
     '["low","high","xhigh","max"]'::jsonb, 'high'),
    ('glm-5.3-flashx-legal', 'glm', 'GLM-5.3-FlashX-Legal', 'glm', 'zhipuai', 1000000, 1000000,
     '{}'::jsonb, TRUE, TRUE, FALSE, FALSE, FALSE, '',
     'zhipu official; priced per docs.bigmodel.cn 2026-12-19',
     '{"billing_mode": "token", "currency": "CNY", "input_price": 0.000002, "output_price": 0.000007, "cache_read_price": 0.00000057}'::jsonb,
     '["low","high","xhigh","max"]'::jsonb, 'high'),
    ('glm-5.2', 'glm', 'GLM-5.2', 'glm', 'zhipuai', 1000000, 1000000,
     '{}'::jsonb, TRUE, TRUE, FALSE, FALSE, FALSE, '',
     'zhipu official; priced per docs.bigmodel.cn 2026-12-19',
     '{"billing_mode": "token", "currency": "CNY", "input_price": 0.000008, "output_price": 0.000028, "cache_read_price": 0.000002}'::jsonb,
     '["low","high","xhigh","max"]'::jsonb, 'high'),
    ('glm-5.1', 'glm', 'GLM-5.1', 'glm', 'zhipuai', 202752, 202752,
     '{}'::jsonb, TRUE, TRUE, FALSE, FALSE, FALSE, '',
     'zhipu official; priced per docs.bigmodel.cn 2026-12-19 (short-context tier)',
     '{"billing_mode": "token", "currency": "CNY", "input_price": 0.000006, "output_price": 0.000024, "cache_read_price": 0.0000013}'::jsonb,
     '["low","high","xhigh","max"]'::jsonb, 'high')
ON CONFLICT (id) DO NOTHING;

-- 2) 已存在行只补空字段（本地库的 glm-5.1 来自 216 播种，身份/上下文由 242/244 补过）
WITH meta(id, platform, display_name, family, owned_by, max_context_window, media, levels, default_level, official_price) AS (
    VALUES
        ('glm-5.4', 'glm', 'GLM-5.4', 'glm', 'zhipuai', 1000000, '{"image": true, "video": true}'::jsonb,
         '["low","high","xhigh","max"]'::jsonb, 'high',
         '{"billing_mode": "token", "currency": "CNY", "input_price": 0.000008, "output_price": 0.000028, "cache_read_price": 0.000002}'::jsonb),
        ('glm-5.3-flashx-legal', 'glm', 'GLM-5.3-FlashX-Legal', 'glm', 'zhipuai', 1000000, '{}'::jsonb,
         '["low","high","xhigh","max"]'::jsonb, 'high',
         '{"billing_mode": "token", "currency": "CNY", "input_price": 0.000002, "output_price": 0.000007, "cache_read_price": 0.00000057}'::jsonb),
        ('glm-5.2', 'glm', 'GLM-5.2', 'glm', 'zhipuai', 1000000, '{}'::jsonb,
         '["low","high","xhigh","max"]'::jsonb, 'high',
         '{"billing_mode": "token", "currency": "CNY", "input_price": 0.000008, "output_price": 0.000028, "cache_read_price": 0.000002}'::jsonb),
        ('glm-5.1', 'glm', 'GLM-5.1', 'glm', 'zhipuai', 202752, '{}'::jsonb,
         '["low","high","xhigh","max"]'::jsonb, 'high',
         '{"billing_mode": "token", "currency": "CNY", "input_price": 0.000006, "output_price": 0.000024, "cache_read_price": 0.0000013}'::jsonb)
)
UPDATE models m
SET platform = COALESCE(NULLIF(m.platform, ''), meta.platform),
    display_name = COALESCE(NULLIF(m.display_name, ''), meta.display_name),
    family = COALESCE(NULLIF(m.family, ''), meta.family),
    owned_by = COALESCE(NULLIF(m.owned_by, ''), meta.owned_by),
    max_context_window = COALESCE(m.max_context_window, meta.max_context_window),
    media = CASE WHEN m.media = '{}'::jsonb AND meta.media <> '{}'::jsonb THEN meta.media ELSE m.media END,
    supported_reasoning_levels = CASE
        WHEN m.supported_reasoning_levels = '[]'::jsonb AND m.default_reasoning_level = '' THEN meta.levels
        ELSE m.supported_reasoning_levels
    END,
    default_reasoning_level = CASE
        WHEN m.supported_reasoning_levels = '[]'::jsonb AND m.default_reasoning_level = '' THEN meta.default_level
        ELSE m.default_reasoning_level
    END,
    official_price = CASE WHEN m.official_price = '{}'::jsonb THEN meta.official_price ELSE m.official_price END,
    updated_at = NOW()
FROM meta
WHERE m.id = meta.id
  AND (
        COALESCE(NULLIF(m.platform, ''), '') = ''
        OR COALESCE(NULLIF(m.display_name, ''), '') = ''
        OR COALESCE(NULLIF(m.family, ''), '') = ''
        OR COALESCE(NULLIF(m.owned_by, ''), '') = ''
        OR (m.max_context_window IS NULL AND meta.max_context_window IS NOT NULL)
        OR (m.media = '{}'::jsonb AND meta.media <> '{}'::jsonb)
        OR (m.supported_reasoning_levels = '[]'::jsonb AND m.default_reasoning_level = '')
        OR m.official_price = '{}'::jsonb
  );

-- 3) GLM 家族里已有思考档位却 is_reasoning=false 的旧行置 true（240 只回填档位、
--    244 只在档位为空时才写 is_reasoning，生产 5.3 系列因此一直是 false）。
UPDATE models
SET is_reasoning = TRUE,
    updated_at = NOW()
WHERE platform = 'glm'
  AND NOT is_reasoning
  AND (supported_reasoning_levels <> '[]'::jsonb OR default_reasoning_level <> '');

-- 4) 默认售价行（官方价 × 1）
INSERT INTO model_prices (model_id, group_id, billing_mode, currency, fx_mode, input_price, output_price,
                          cache_write_price, cache_read_price, input_price_priority, output_price_priority,
                          image_output_price, price_mode, price_multiplier)
VALUES
    ('glm-5.4',               NULL, 'token', 'CNY', 'manual', 8e-06,   28e-06,  NULL, 2e-06,    NULL, NULL, NULL, 'official', 1),
    ('glm-5.3-flashx-legal',  NULL, 'token', 'CNY', 'manual', 2e-06,   7e-06,   NULL, 0.57e-06, NULL, NULL, NULL, 'official', 1),
    ('glm-5.2',               NULL, 'token', 'CNY', 'manual', 8e-06,   28e-06,  NULL, 2e-06,    NULL, NULL, NULL, 'official', 1),
    ('glm-5.1',               NULL, 'token', 'CNY', 'manual', 6e-06,   24e-06,  NULL, 1.3e-06,  NULL, NULL, NULL, 'official', 1)
ON CONFLICT (model_id) WHERE group_id IS NULL DO NOTHING;

-- 一致性断言：四个模型必须启用、有官方价、有非空默认售价行；GLM 家族不得再有
-- 「有档位却 is_reasoning=false」的行。
DO $$
DECLARE
    bad_model int;
    bad_price int;
    bad_reasoning int;
BEGIN
    SELECT count(*) INTO bad_model
    FROM unnest(ARRAY['glm-5.4', 'glm-5.3-flashx-legal', 'glm-5.2', 'glm-5.1']) AS v(id)
    LEFT JOIN models m ON m.id = v.id
    WHERE m.id IS NULL
       OR NOT m.enabled
       OR m.retired
       OR m.official_price = '{}'::jsonb
       OR COALESCE(m.official_price->>'currency', '') <> 'CNY'
       OR m.supported_reasoning_levels = '[]'::jsonb;
    IF bad_model > 0 THEN
        RAISE EXCEPTION '248 GLM latest models incomplete: % rows missing/disabled/unpriced', bad_model;
    END IF;

    SELECT count(*) INTO bad_price
    FROM unnest(ARRAY['glm-5.4', 'glm-5.3-flashx-legal', 'glm-5.2', 'glm-5.1']) AS v(id)
    LEFT JOIN model_prices p ON p.model_id = v.id AND p.group_id IS NULL AND p.enabled
    WHERE p.id IS NULL
       OR (p.input_price IS NULL AND p.output_price IS NULL)
       OR p.currency <> 'CNY'
       OR p.price_mode <> 'official';
    IF bad_price > 0 THEN
        RAISE EXCEPTION '248 GLM latest models: % default price rows missing/empty/non-official', bad_price;
    END IF;

    SELECT count(*) INTO bad_reasoning
    FROM models
    WHERE platform = 'glm'
      AND NOT is_reasoning
      AND (supported_reasoning_levels <> '[]'::jsonb OR default_reasoning_level <> '');
    IF bad_reasoning > 0 THEN
        RAISE EXCEPTION '248 GLM reasoning flags incomplete: % rows have levels but is_reasoning=false', bad_reasoning;
    END IF;
END $$;
