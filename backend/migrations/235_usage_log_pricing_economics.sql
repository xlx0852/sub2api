-- 235: P0 usage_logs 销售/采购/毛利可观测列（纯增量，禁止回填）。
--
-- 目的：把当前混在 total_cost / actual_cost / account_stats_cost 里的口径先冻结成
-- 可独立演进的新字段。旧字段和旧查询保持原语义；历史行保持 NULL，不能把缺失的
-- 采购成本伪装成 0。后续 P1/P2 再迁移读路径和成本层。

ALTER TABLE usage_logs
    ADD COLUMN IF NOT EXISTS sales_cost NUMERIC(20, 10),
    ADD COLUMN IF NOT EXISTS purchase_cost NUMERIC(20, 10),
    ADD COLUMN IF NOT EXISTS purchase_currency VARCHAR(3),
    ADD COLUMN IF NOT EXISTS purchase_fx_rate NUMERIC(12, 6),
    ADD COLUMN IF NOT EXISTS gross_profit NUMERIC(20, 10),
    ADD COLUMN IF NOT EXISTS pricing_snapshot JSONB;

COMMENT ON COLUMN usage_logs.sales_cost IS 'P0 销售口径倍率前金额（与 total_cost 同值双写；历史 NULL 表示未双写）';
COMMENT ON COLUMN usage_logs.purchase_cost IS 'P0 本次请求采购成本快照；无法确定时 NULL，禁止按 0 回填';
COMMENT ON COLUMN usage_logs.purchase_currency IS 'P0 采购成本币种（USD/CNY）';
COMMENT ON COLUMN usage_logs.purchase_fx_rate IS 'P0 采购/售价换汇快照（本次实际使用的汇率）';
COMMENT ON COLUMN usage_logs.gross_profit IS 'P0 毛利快照 = 用户实扣折算 - 采购成本；缺失任一侧时 NULL';
COMMENT ON COLUMN usage_logs.pricing_snapshot IS 'P0 价格来源、版本、成本基、倍率等 JSON 快照';
