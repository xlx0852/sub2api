package service

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
)

// Shared test double for Grok token refresh tests.
type grokOAuthClientStub struct {
	refreshResponse *xai.TokenResponse
}

func (s *grokOAuthClientStub) ExchangeCode(context.Context, string, string, string, string, string) (*xai.TokenResponse, error) {
	return &xai.TokenResponse{}, nil
}
func (s *grokOAuthClientStub) RefreshToken(context.Context, string, string, string) (*xai.TokenResponse, error) {
	return s.refreshResponse, nil
}
func (s *grokOAuthClientStub) RefreshTokenAtEndpoint(context.Context, string, string, string, string) (*xai.TokenResponse, error) {
	return s.refreshResponse, nil
}
func (s *grokOAuthClientStub) StartDeviceFlow(context.Context, string, string, string) (*xai.DeviceCodeResponse, error) {
	return nil, nil
}
func (s *grokOAuthClientStub) PollDeviceToken(context.Context, string, string, string, string) (*xai.DeviceTokenResponse, error) {
	return nil, nil
}
