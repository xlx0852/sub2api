package service

import (
	"context"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// WeChatPaymentOAuthConfig is the minimal WeChat Official Account OAuth
// configuration used to obtain an OpenID for in-app WeChat Pay (JSAPI).
type WeChatPaymentOAuthConfig struct {
	MPAppID     string
	MPAppSecret string
}

// GetWeChatPaymentOAuthConfig returns the WeChat payment OAuth credential from
// process configuration. Third-party login is retired; payment OAuth remains
// available when the deployment explicitly configures the MP app credentials.
func (s *SettingService) GetWeChatPaymentOAuthConfig(_ context.Context) (WeChatPaymentOAuthConfig, error) {
	if s == nil || s.cfg == nil {
		return WeChatPaymentOAuthConfig{}, infraerrors.ServiceUnavailable("CONFIG_NOT_READY", "config not loaded")
	}
	cfg := s.cfg.WeChatPaymentOAuth
	appID := strings.TrimSpace(cfg.MPAppID)
	appSecret := strings.TrimSpace(cfg.MPAppSecret)
	if !cfg.Enabled || appID == "" || appSecret == "" {
		return WeChatPaymentOAuthConfig{}, infraerrors.NotFound("OAUTH_DISABLED", "wechat payment oauth is disabled")
	}
	return WeChatPaymentOAuthConfig{MPAppID: appID, MPAppSecret: appSecret}, nil
}
