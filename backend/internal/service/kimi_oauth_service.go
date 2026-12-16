package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/kimi"
	"github.com/Wei-Shaw/sub2api/internal/ports"
	"github.com/google/uuid"
)

const (
	kimiTokenRefreshSkew = 5 * time.Minute
)

type KimiOAuthClient = ports.KimiOAuthClient

type KimiOAuthService struct {
	proxyRepo   ProxyRepository
	oauthClient KimiOAuthClient
	now         func() time.Time
}

func NewKimiOAuthService(proxyRepo ProxyRepository, oauthClient KimiOAuthClient) *KimiOAuthService {
	return &KimiOAuthService{proxyRepo: proxyRepo, oauthClient: oauthClient, now: time.Now}
}

func defaultKimiDeviceHeaders(deviceID string) kimi.DeviceHeaders {
	hostname, _ := os.Hostname()
	if strings.TrimSpace(hostname) == "" {
		hostname = "cli-proxy"
	}
	osName := runtime.GOOS
	switch osName {
	case "darwin":
		osName = "macOS"
	case "windows":
		osName = "Windows"
	case "linux":
		osName = "Linux"
	}
	return kimi.DeviceHeaders{DeviceID: deviceID, DeviceName: hostname, DeviceModel: osName + " " + runtime.GOARCH}
}

func randomKimiDeviceID() (string, error) {
	deviceID, err := uuid.NewRandom()
	if err != nil {
		return "", err
	}
	return deviceID.String(), nil
}

func (s *KimiOAuthService) RefreshAccountToken(ctx context.Context, account *Account) (*KimiOAuthTokenInfo, error) {
	if account == nil || account.Platform != PlatformKimi || account.Type != AccountTypeOAuth {
		return nil, infraerrors.New(http.StatusBadRequest, "KIMI_OAUTH_INVALID_ACCOUNT", "account is not a Kimi OAuth account")
	}
	refreshToken := strings.TrimSpace(account.GetCredential("refresh_token"))
	if refreshToken == "" {
		return nil, infraerrors.New(http.StatusBadRequest, "KIMI_OAUTH_NO_REFRESH_TOKEN", "Kimi refresh token is missing")
	}
	proxyURL, err := s.proxyURL(ctx, account.ProxyID)
	if err != nil {
		return nil, err
	}
	headers := kimi.DeviceHeaders{
		DeviceID: account.GetCredential("device_id"), DeviceName: account.GetCredential("device_name"), DeviceModel: account.GetCredential("device_model"),
	}
	if strings.TrimSpace(headers.DeviceID) == "" {
		// CPA generates an in-memory device identity when older credentials do
		// not contain one. Keep refresh compatible with those credentials and
		// let BuildAccountCredentials persist the generated ID for subsequent
		// requests, while preserving any existing device name/model below.
		deviceID, errID := randomKimiDeviceID()
		if errID != nil {
			return nil, infraerrors.Newf(http.StatusInternalServerError, "KIMI_OAUTH_DEVICE_FAILED", "generate device identity: %v", errID)
		}
		headers.DeviceID = deviceID
	}
	defaults := defaultKimiDeviceHeaders(headers.DeviceID)
	if headers.DeviceName == "" {
		headers.DeviceName = defaults.DeviceName
	}
	if headers.DeviceModel == "" {
		headers.DeviceModel = defaults.DeviceModel
	}
	token, err := s.oauthClient.RefreshToken(ctx, refreshToken, proxyURL, headers)
	if err != nil {
		return nil, err
	}
	if token == nil || strings.TrimSpace(token.AccessToken) == "" {
		return nil, infraerrors.New(http.StatusBadGateway, "KIMI_OAUTH_INVALID_TOKEN_RESPONSE", "Kimi returned an empty access token")
	}
	info := s.tokenInfo(token, headers)
	if info.RefreshToken == "" {
		info.RefreshToken = refreshToken
	}
	return info, nil
}

func (s *KimiOAuthService) BuildAccountCredentials(token *KimiOAuthTokenInfo) map[string]any {
	if token == nil {
		return nil
	}
	userID := strings.TrimSpace(token.UserID)
	if userID == "" {
		userID = kimiUserIDFromAccessToken(token.AccessToken)
	}
	credentials := map[string]any{
		"access_token": token.AccessToken, "token_type": token.TokenType,
		"expires_at": time.Unix(token.ExpiresAt, 0).UTC().Format(time.RFC3339),
		"device_id":  token.DeviceID, "device_name": token.DeviceName, "device_model": token.DeviceModel,
		"client_id": kimi.ClientID, "base_url": kimi.CodingBaseURL,
	}
	if userID != "" {
		// Stable account identity for CreateAccount merge. Kimi device tokens do
		// not expose a real email; user_id/sub from the access JWT is the only
		// durable subject. Store it as both user_id and email so the existing
		// platform+email OAuth merge path can collapse re-logins into one row.
		credentials["user_id"] = userID
		credentials["email"] = userID
	}
	if token.RefreshToken != "" {
		credentials["refresh_token"] = token.RefreshToken
	}
	if token.Scope != "" {
		credentials["scope"] = token.Scope
	}
	return credentials
}

func (s *KimiOAuthService) tokenInfo(token *kimi.TokenResponse, headers kimi.DeviceHeaders) *KimiOAuthTokenInfo {
	expiresIn := int64(token.ExpiresIn)
	if expiresIn <= 0 {
		expiresIn = kimi.DefaultAccessTokenExpiresIn
	}
	tokenType := strings.TrimSpace(token.TokenType)
	if tokenType == "" {
		tokenType = "Bearer"
	}
	return &KimiOAuthTokenInfo{
		AccessToken: token.AccessToken, RefreshToken: token.RefreshToken, TokenType: tokenType, Scope: token.Scope,
		ExpiresIn: expiresIn, ExpiresAt: s.now().Add(time.Duration(expiresIn) * time.Second).Unix(),
		DeviceID: headers.DeviceID, DeviceName: headers.DeviceName, DeviceModel: headers.DeviceModel,
		UserID: kimiUserIDFromAccessToken(token.AccessToken),
	}
}

// kimiUserIDFromAccessToken extracts the durable Kimi subject from a JWT access
// token without verifying the signature (identity is used only as a local merge
// key after a successful OAuth exchange). Prefer user_id, then sub.
func kimiUserIDFromAccessToken(accessToken string) string {
	accessToken = strings.TrimSpace(accessToken)
	parts := strings.Split(accessToken, ".")
	if len(parts) < 2 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		payload, err = base64.URLEncoding.DecodeString(parts[1])
		if err != nil {
			return ""
		}
	}
	var claims struct {
		UserID string `json:"user_id"`
		Sub    string `json:"sub"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return ""
	}
	if id := strings.TrimSpace(claims.UserID); id != "" {
		return id
	}
	return strings.TrimSpace(claims.Sub)
}

func (s *KimiOAuthService) proxyURL(ctx context.Context, proxyID *int64) (string, error) {
	if proxyID == nil {
		return "", nil
	}
	if s.proxyRepo == nil {
		return "", infraerrors.New(http.StatusBadRequest, "KIMI_OAUTH_PROXY_NOT_AVAILABLE", "proxy repository is not available")
	}
	proxy, err := s.proxyRepo.GetByID(ctx, *proxyID)
	if err != nil {
		return "", infraerrors.Newf(http.StatusBadRequest, "KIMI_OAUTH_PROXY_NOT_FOUND", "proxy not found: %v", err)
	}
	if proxy == nil {
		return "", infraerrors.New(http.StatusBadRequest, "KIMI_OAUTH_PROXY_NOT_FOUND", "proxy not found")
	}
	return proxy.URL(), nil
}
