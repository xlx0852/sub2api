-- 245: 合并重复的 deepseek-v4-1-flash-1017-uncensored 历史拼写。
--
-- 生产历史同时存在连字符和点号两个注册表 ID；两者同价且都启用。
-- 连字符 ID 有 Venice 成本基、账号映射、调度诊断和历史用量，作为唯一目标；
-- 点号 ID 保留为 alias，避免旧客户端请求失败。
--
-- 幂等：重复执行无副作用。

INSERT INTO model_aliases (alias, platform, model_id, kind)
VALUES (
    'deepseek-v4.1-flash-1017-uncensored',
    'deepseek',
    'deepseek-v4-1-flash-1017-uncensored',
    'alias'
)
ON CONFLICT (alias, platform) DO UPDATE
SET model_id = EXCLUDED.model_id,
    kind = EXCLUDED.kind;

UPDATE channel_model_pricing
SET models = CASE
        WHEN jsonb_typeof(models) = 'array' THEN (
            SELECT COALESCE(jsonb_agg(value), '[]'::jsonb)
            FROM (
                SELECT DISTINCT value
                FROM jsonb_array_elements(models)
                WHERE value <> '"deepseek-v4.1-flash-1017-uncensored"'::jsonb
            ) AS deduped
        )
        ELSE models
    END,
    updated_at = NOW()
WHERE jsonb_typeof(models) = 'array'
  AND models @> '["deepseek-v4.1-flash-1017-uncensored"]'::jsonb;

DELETE FROM models
WHERE id = 'deepseek-v4.1-flash-1017-uncensored'
  AND EXISTS (
      SELECT 1
      FROM models
      WHERE id = 'deepseek-v4-1-flash-1017-uncensored'
  );

DO $$
DECLARE
    duplicated_model int;
    duplicated_price int;
    bad_channel_pricing int;
BEGIN
    SELECT count(*) INTO duplicated_model
    FROM models
    WHERE id = 'deepseek-v4.1-flash-1017-uncensored';
    SELECT count(*) INTO duplicated_price
    FROM model_prices
    WHERE model_id = 'deepseek-v4.1-flash-1017-uncensored';
    SELECT count(*) INTO bad_channel_pricing
    FROM channel_model_pricing
    WHERE jsonb_typeof(models) = 'array'
      AND models @> '["deepseek-v4.1-flash-1017-uncensored"]'::jsonb;

    IF duplicated_model > 0 OR duplicated_price > 0 OR bad_channel_pricing > 0 THEN
        RAISE EXCEPTION '245 model dedup incomplete: model=%, price=%, channel_pricing=%',
            duplicated_model, duplicated_price, bad_channel_pricing;
    END IF;

    IF NOT EXISTS (
        SELECT 1
        FROM model_aliases
        WHERE alias = 'deepseek-v4.1-flash-1017-uncensored'
          AND platform = 'deepseek'
          AND model_id = 'deepseek-v4-1-flash-1017-uncensored'
          AND kind = 'alias'
    ) THEN
        RAISE EXCEPTION '245 model alias missing';
    END IF;
END $$;
