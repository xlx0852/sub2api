-- 225: 清理 o10.top 已下架的 Gemini 旧模型，并把 Gemini 默认测试模型改到在用型号。
--
-- 背景（2026-12-04）：o10.top 已整族下架 gemini-4-argon 与 gemini-3.5-flash / gemini-3.1-*。
-- 实测（直连上游 generateContent）：全部 404 "is not available"；经网关（group 51 / 34）
-- 也是 404 "not supported by any configured account"。三条路径一致，确认不是配置问题。
--
-- 保留而不是删除的原因：usage_logs 里有历史行（argon 30 天 76 次），删除 models 行会让
-- 历史归属失去登记信息。标 retired 后：
--   * registry overlay 把 retired 落入 RetiredIDs，模型不再出现在可选清单；
--   * 价格行保留，历史账单可回查。
--
-- 幂等：全部 UPDATE，重复执行结果一致；末尾断言。

-- 1) 三个 gemini 旧模型标 retired 且下架（models 有 CHECK: NOT (retired AND enabled)）。
UPDATE models
SET retired = TRUE, enabled = FALSE, updated_at = NOW()
WHERE platform = 'gemini'
  AND id IN ('gemini-3.5-flash', 'gemini-3.1-pro-preview', 'gemini-3.1-pro-preview-customtools', 'gemini-3.1-flash-image');

-- 2) gemini-4-argon 历史上被标成 platform='openai'（登记错误），一并标 retired。
UPDATE models
SET retired = TRUE, enabled = FALSE, updated_at = NOW()
WHERE id IN ('gemini-4-argon', 'gemini-4-argon-low', 'gemini-4-argon-medium', 'gemini-4-argon-high');

-- 3) Gemini 默认测试模型改到实测在用的 gemini-4-neon（原 gemini-3.5-flash 已 404，
--    留着会让账号测试/诊断持续失败）。
UPDATE models
SET is_default_test = FALSE, updated_at = NOW()
WHERE platform = 'gemini' AND is_default_test AND id <> 'gemini-4-neon';

UPDATE models
SET is_default_test = TRUE, updated_at = NOW()
WHERE id = 'gemini-4-neon';

-- 4) 停用仍指向已下架模型的定时测试计划（#113 指向 gemini-3.5-flash）。
UPDATE scheduled_test_plans
SET enabled = FALSE, updated_at = NOW()
WHERE enabled = TRUE
  AND model_id IN ('gemini-3.5-flash', 'gemini-3.1-pro-preview', 'gemini-3.1-pro-preview-customtools', 'gemini-3.1-flash-image');

-- 5) 分组模型清单里剔除已下架条目（避免分组页面列出打不通的模型）。
UPDATE groups
SET models_list_config = jsonb_set(
        models_list_config,
        '{models}',
        (
            SELECT COALESCE(jsonb_agg(m), '[]'::jsonb)
            FROM jsonb_array_elements(models_list_config->'models') AS m
            WHERE m #>> '{}' NOT IN (
                'gemini-3.5-flash', 'gemini-3.1-pro-preview',
                'gemini-3.1-pro-preview-customtools', 'gemini-3.1-flash-image',
                'gemini-4-argon', 'gemini-4-argon-low',
                'gemini-4-argon-medium', 'gemini-4-argon-high'
            )
        )
    ),
    updated_at = NOW()
WHERE deleted_at IS NULL
  AND models_list_config ? 'models'
  AND jsonb_typeof(models_list_config->'models') = 'array'
  AND EXISTS (
      SELECT 1 FROM jsonb_array_elements(models_list_config->'models') AS m
      WHERE m #>> '{}' IN (
          'gemini-3.5-flash', 'gemini-3.1-pro-preview',
          'gemini-3.1-pro-preview-customtools', 'gemini-3.1-flash-image',
          'gemini-4-argon', 'gemini-4-argon-low',
          'gemini-4-argon-medium', 'gemini-4-argon-high'
      )
  );

-- 一致性断言。
DO $$
DECLARE
    live_stale int;
    default_tests int;
    default_is_neon int;
BEGIN
    -- 已下架模型不能仍处于"启用且未退役"。
    SELECT count(*) INTO live_stale
    FROM models
    WHERE id IN ('gemini-3.5-flash', 'gemini-3.1-pro-preview', 'gemini-3.1-pro-preview-customtools',
                 'gemini-3.1-flash-image', 'gemini-4-argon', 'gemini-4-argon-low',
                 'gemini-4-argon-medium', 'gemini-4-argon-high')
      AND enabled AND NOT retired;
    IF live_stale > 0 THEN
        RAISE EXCEPTION '% retired gemini models are still enabled — aborting', live_stale;
    END IF;

    -- gemini 平台必须恰好有一个默认测试模型。
    SELECT count(*) INTO default_tests FROM models WHERE platform = 'gemini' AND is_default_test;
    IF default_tests <> 1 THEN
        RAISE EXCEPTION 'gemini default test model count = %, expected 1 — aborting', default_tests;
    END IF;

    SELECT count(*) INTO default_is_neon FROM models WHERE id = 'gemini-4-neon' AND is_default_test AND enabled;
    IF default_is_neon <> 1 THEN
        RAISE EXCEPTION 'gemini default test model is not gemini-4-neon — aborting';
    END IF;
END $$;
