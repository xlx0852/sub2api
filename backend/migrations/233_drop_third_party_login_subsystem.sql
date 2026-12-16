-- Third-party login subsystem retired: LinuxDo, WeChat, OIDC, DingTalk,
-- GitHub and Google sign-in flows, pending-auth sessions, and login-specific
-- settings have been removed. Payment OAuth (wxpay JSAPI) is retained and is
-- configured through wechat_payment_oauth, not these settings.
DROP TABLE IF EXISTS identity_adoption_decisions;
DROP TABLE IF EXISTS auth_identity_channels;
DROP TABLE IF EXISTS pending_auth_sessions;

DELETE FROM auth_identities
WHERE provider_type <> 'email';

DELETE FROM user_provider_default_grants
WHERE provider_type <> 'email';

DELETE FROM settings
WHERE key LIKE 'linuxdo_connect_%'
   OR key LIKE 'dingtalk_connect_%'
   OR key LIKE 'wechat_connect_%'
   OR key LIKE 'oidc_connect_%'
   OR key LIKE 'github_oauth_%'
   OR key LIKE 'google_oauth_%'
   OR key = 'force_email_on_third_party_signup'
   OR key LIKE 'auth_source_default_linuxdo_%'
   OR key LIKE 'auth_source_default_oidc_%'
   OR key LIKE 'auth_source_default_wechat_%'
   OR key LIKE 'auth_source_default_github_%'
   OR key LIKE 'auth_source_default_google_%'
   OR key LIKE 'auth_source_default_dingtalk_%';
