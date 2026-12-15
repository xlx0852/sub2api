-- Profit analysis module is fully retired: profit service/repos/handlers, account
-- cost config schema, subscription cycle/termination/refund ledgers, and the
-- frontend Profit page and cost-config UI were removed. Drop the storage tables
-- now that no code path references them.
DROP TABLE IF EXISTS account_subscription_refunds;
DROP TABLE IF EXISTS account_subscription_terminations;
DROP TABLE IF EXISTS account_subscription_cycles;
DROP TABLE IF EXISTS account_cost_configs;
