-- Risk control module (content moderation + retrospective risk review) is fully
-- retired: admin routes/handlers, services, repositories, gateway moderation
-- hooks, notification email events, frontend RiskControlView and settings
-- switches were removed. Drop the storage tables and stale settings keys.
DROP TABLE IF EXISTS content_moderation_risk_events;
DROP TABLE IF EXISTS content_moderation_user_risk_profiles;
DROP TABLE IF EXISTS content_moderation_review_items;
DROP TABLE IF EXISTS content_moderation_review_runs;
DROP TABLE IF EXISTS content_moderation_evidence_access_grants;
DROP TABLE IF EXISTS content_moderation_operator_audits;
DROP TABLE IF EXISTS content_moderation_evidence;
DROP TABLE IF EXISTS content_moderation_logs;

DELETE FROM settings
WHERE key IN (
    'risk_control_enabled',
    'content_moderation_config',
    'cyber_session_block_enabled',
    'cyber_session_block_ttl_seconds'
);

DELETE FROM settings
WHERE key LIKE 'notification_email_template:content_moderation.%'
   OR key LIKE 'notification_email_preference:content_moderation.%'
   OR key LIKE 'notification_email_preference:v2:content_moderation.%';
