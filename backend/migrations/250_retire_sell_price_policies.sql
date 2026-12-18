-- 250: 下线售价策略实体（原「渠道」）。
--
-- 后台渠道/售价策略页面与全部管理端点已移除，运行时也不再按分组解析策略：
-- 模型路由由账号级映射决定，售价由 model_prices 决定。生产仅存两张空壳策略
-- （#4 GPT Pro 售价、#8 国模无 s 售价），除分组绑定外无任何配置。
--
-- 一并移除 P4.1 的三个别名视图与 groups.sell_price_policy_id。
-- usage_logs.channel_id / pricing_policy_id 两列保留：回滚到旧二进制时用量写入
-- 仍依赖它们，新代码不再写入（恒为 NULL），观察期后另行删列。
-- 幂等：重复执行无副作用。

DROP VIEW IF EXISTS group_sell_price_bindings;
DROP VIEW IF EXISTS sell_price_policy_groups;
DROP VIEW IF EXISTS sell_price_policies;

DROP TABLE IF EXISTS channel_groups;

ALTER TABLE groups DROP COLUMN IF EXISTS sell_price_policy_id;

DROP TABLE IF EXISTS channels;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'public'
          AND c.relkind IN ('r', 'p', 'v', 'S')
          AND (c.relname LIKE 'channel%' OR c.relname LIKE 'sell\_price\_polic%'
               OR c.relname = 'group_sell_price_bindings')
    ) THEN
        RAISE EXCEPTION '250 sell-price policy relations still present';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM pg_attribute
        WHERE attrelid = 'groups'::regclass
          AND attname = 'sell_price_policy_id'
          AND NOT attisdropped
    ) THEN
        RAISE EXCEPTION '250 groups.sell_price_policy_id still present';
    END IF;
END $$;
