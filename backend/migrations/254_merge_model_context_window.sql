-- 254: 合并模型上下文上限字段，只保留 models.context_window。
--
-- 背景：context_window / max_context_window 长期同值，仅少数模型不同
-- （gpt-6-astra 272000/872000、Jev 65536/262144）。运行时无人用这两个
-- 注册表值做路由或计费决策，只在 catalog overlay 与后台展示透传。
-- 合并口径：context_window 取两者中较大者（上限），max_context_window 列删除；
-- catalog schema 与对外模型接口仍保留 max_context_window 字段，值恒等于
-- context_window，bootstrap 组装时回填。
-- 幂等：重复执行无副作用（列已不存在即跳过）。

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'models' AND column_name = 'max_context_window'
    ) THEN
        EXECUTE 'UPDATE models
                  SET context_window = GREATEST(context_window, max_context_window)
                  WHERE max_context_window IS NOT NULL
                    AND (context_window IS NULL OR max_context_window > context_window)';
        EXECUTE 'ALTER TABLE models DROP COLUMN max_context_window';
    END IF;
END $$;

DO $$
DECLARE
    col_exists boolean;
BEGIN
    SELECT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'models' AND column_name = 'max_context_window'
    ) INTO col_exists;
    IF col_exists THEN
        RAISE EXCEPTION '254 max_context_window column still present';
    END IF;
END $$;
