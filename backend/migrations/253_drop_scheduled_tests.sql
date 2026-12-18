-- 253: 下线定时诊断（scheduled tests）。
--
-- 定时诊断计划/结果与 runner 已从后端整体移除：账号连通性验证只保留手动
-- 「测试」入口（POST /admin/accounts/:id/test 的 SSE 探测，含诊断探针），
-- 不再有按 cron 自动跑测试的计划表。账号列表的 diagnostics_* 状态字段与
-- 前端抽屉「诊断」Tab 一并移除。
--
-- 定时诊断曾是模型删除护栏的引用源之一（scheduled_test kind）；
-- 该检查随本迁移对应的代码删除一并移除。
-- 幂等：重复执行无副作用。

DROP TABLE IF EXISTS scheduled_test_results;
DROP TABLE IF EXISTS scheduled_test_plans;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'public'
          AND c.relkind IN ('r', 'p', 'S')
          AND c.relname IN ('scheduled_test_plans', 'scheduled_test_results')
    ) THEN
        RAISE EXCEPTION '253 scheduled test tables still present';
    END IF;
END $$;
