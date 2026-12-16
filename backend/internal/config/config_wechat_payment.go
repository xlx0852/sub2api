package config

// WeChatPaymentOAuthConfig holds the minimal Official Account OAuth
// credential used to acquire an OpenID for in-app WeChat JSAPI payments.
type WeChatPaymentOAuthConfig struct {
	Enabled     bool   `mapstructure:"enabled"`
	MPAppID     string `mapstructure:"mp_app_id"`
	MPAppSecret string `mapstructure:"mp_app_secret"`
}
