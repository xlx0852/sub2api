-- 251: 模型注册表补充输出上限、输入类型与模型能力元数据。
--
-- 背景：模型注册页需要展示/编辑最大输出 Token、输入类型（文本/图片/视频/PDF）
-- 以及模型能力（结构化输出/原生联网搜索/对话中系统消息）。已有 media/JSON
-- 仍服务于运行时能力判断，本迁移新增独立字段，避免改变现有语义。
--
-- 口径：
--   * max_output_tokens 可空，NULL 表示未配置；
--   * input_types 为 JSONB 数组，文本始终保留，默认 ["text"]；
--   * supports_system_messages 默认 TRUE，其余能力默认 FALSE；
--   * 按已有 media 回填可确定的 image/video 输入类型；
--   * 对已知模型回填最大输出与能力；只更新仍为空/默认值的行，重复执行无副作用。

ALTER TABLE models
    ADD COLUMN IF NOT EXISTS max_output_tokens BIGINT;
ALTER TABLE models
    ADD COLUMN IF NOT EXISTS input_types JSONB NOT NULL DEFAULT '["text"]'::jsonb;
ALTER TABLE models
    ADD COLUMN IF NOT EXISTS supports_structured_outputs BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE models
    ADD COLUMN IF NOT EXISTS supports_web_search BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE models
    ADD COLUMN IF NOT EXISTS supports_system_messages BOOLEAN NOT NULL DEFAULT TRUE;

-- 251 只新增列，旧行按默认值保留。

-- 由现有 media 回填输入类型（image / image_input / video）。
UPDATE models m
SET input_types = (
    SELECT jsonb_agg(v.t ORDER BY v.ord)
    FROM (VALUES ('text', 1), ('image', 2), ('video', 3), ('pdf', 4)) AS v(t, ord)
    WHERE v.t = 'text'
       OR (v.t = 'image' AND (
            COALESCE(m.media->>'image', 'false') = 'true'
            OR COALESCE(m.media->>'image_input', 'false') = 'true'
       ))
       OR (v.t = 'video' AND COALESCE(m.media->>'video', 'false') = 'true')
)
WHERE m.input_types = '["text"]'::jsonb
  AND m.media IS NOT NULL
  AND m.media <> '{}'::jsonb;

-- 已知模型的最大输出 Token 回填。
UPDATE models
SET max_output_tokens = 384000
WHERE id IN (
    'deepseek-v4-flash',
    'deepseek-v4-pro',
    'deepseek-flash',
    'deepseek-v4-flash-vision-exp',
    'deepseek-v4.1-flash',
    'deepseek-v4.1-flash-1017'
)
  AND max_output_tokens IS NULL;

UPDATE models
SET max_output_tokens = 128000
WHERE id = 'gpt-6-astra'
  AND max_output_tokens IS NULL;

-- 已知模型能力回填（首次补齐；后续可在后台编辑）。
UPDATE models
SET supports_structured_outputs = TRUE,
    supports_web_search = TRUE
WHERE id = 'gpt-6-astra'
  AND supports_structured_outputs = FALSE
  AND supports_web_search = FALSE;

UPDATE models
SET supports_structured_outputs = TRUE
WHERE id IN (
    'deepseek-v4-flash',
    'deepseek-v4-pro',
    'deepseek-flash',
    'deepseek-v4-flash-vision-exp',
    'deepseek-v4.1-flash',
    'deepseek-v4.1-flash-1017'
)
  AND supports_structured_outputs = FALSE;

DO $$
DECLARE
    present int;
BEGIN
    SELECT count(DISTINCT column_name) INTO present
    FROM information_schema.columns
    WHERE table_schema = 'public'
      AND table_name = 'models'
      AND column_name IN (
          'max_output_tokens',
          'input_types',
          'supports_structured_outputs',
          'supports_web_search',
          'supports_system_messages'
      );
    IF present <> 5 THEN
        RAISE EXCEPTION '251 model registry profile columns missing: %/5', present;
    END IF;
END $$;
