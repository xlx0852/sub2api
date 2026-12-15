-- Legacy user subscription/quota subsystem retired: subscription services, repos,
-- handlers, payment plans, and settings were removed. Drop leftover columns that
-- reference user_subscriptions, then remove the tables and stale settings keys.
ALTER TABLE usage_logs DROP COLUMN IF EXISTS subscription_id;
ALTER TABLE billing_usage_entries DROP COLUMN IF EXISTS subscription_id;
ALTER TABLE payment_orders DROP COLUMN IF EXISTS plan_id;
ALTER TABLE payment_orders DROP COLUMN IF EXISTS subscription_group_id;
ALTER TABLE payment_orders DROP COLUMN IF EXISTS subscription_days;

DROP TABLE IF EXISTS user_subscriptions;
DROP TABLE IF EXISTS subscription_plans;
DROP TABLE IF EXISTS user_subscription_retirement_audit;

DELETE FROM settings
WHERE key IN (
    'purchase_subscription_enabled',
    'purchase_subscription_url',
    'default_subscriptions',
    'subscription_expiry_notify_enabled',
    'SUBSCRIPTION_USD_TO_CNY_RATE'
)
   OR key LIKE 'auth_source_default_%_subscriptions';
