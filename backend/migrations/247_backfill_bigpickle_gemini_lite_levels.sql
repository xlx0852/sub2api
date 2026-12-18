-- 247: 补两个被 246 遗漏的推理模型思考档位。
--
--   * big-pickle：OpenCode 推理模型（models.dev reasoning=true，仅 toggle，无 effort 列表），
--     按 246 的固定档口径登记为 high；仅当为空行时更新；
--   * gemini-3.5-flash-lite：Gemini 3.5 Flash Lite 家族，models.dev 列出
--     minimal/low/medium/high；沿用 Gemini 家族默认 medium。
--
-- 幂等：只更新仍为空（supported='[]' 且 default=''）的行；重复执行 UPDATE 0。

WITH cfg(id, levels, def) AS (
    VALUES
        ('big-pickle',             '[]'::jsonb, 'high'),
        ('gemini-3.5-flash-lite',  '["minimal","low","medium","high"]'::jsonb, 'medium')
)
UPDATE models m
SET supported_reasoning_levels = cfg.levels,
    default_reasoning_level = cfg.def,
    is_reasoning = TRUE,
    updated_at = NOW()
FROM cfg
WHERE m.id = cfg.id
  AND m.supported_reasoning_levels = '[]'::jsonb
  AND m.default_reasoning_level = ''
  AND m.enabled
  AND NOT m.retired;

DO $$
DECLARE
    bad int;
BEGIN
    SELECT count(*) INTO bad
    FROM models
    WHERE enabled AND NOT retired
      AND id IN ('big-pickle', 'gemini-3.5-flash-lite')
      AND supported_reasoning_levels = '[]'::jsonb
      AND default_reasoning_level = '';
    IF bad > 0 THEN
        RAISE EXCEPTION '247 reasoning level backfill incomplete: % models still empty', bad;
    END IF;
END $$;
