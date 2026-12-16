package service

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

const (
	geminiTokenCacheSkew = 5 * time.Minute
)

// GeminiTokenProvider reads cached credentials for legacy Gemini OAuth rows.
// New Gemini OAuth authorization and token refresh are retired; use API Key accounts.
type GeminiTokenProvider struct {
	accountRepo AccountRepository
	tokenCache  GeminiTokenCache
}

func NewGeminiTokenProvider(
	accountRepo AccountRepository,
	tokenCache GeminiTokenCache,
) *GeminiTokenProvider {
	return &GeminiTokenProvider{
		accountRepo: accountRepo,
		tokenCache:  tokenCache,
	}
}

func (p *GeminiTokenProvider) GetAccessToken(ctx context.Context, account *Account) (string, error) {
	if account == nil {
		return "", errors.New("account is nil")
	}
	if account.Type == AccountTypeServiceAccount {
		return "", ErrRetiredVertexServiceAccount
	}
	if account.Platform != PlatformGemini || account.Type != AccountTypeOAuth {
		return "", errors.New("not a gemini oauth account")
	}

	cacheKey := GeminiTokenCacheKey(account)
	if p.tokenCache != nil {
		if token, err := p.tokenCache.GetAccessToken(ctx, cacheKey); err == nil && strings.TrimSpace(token) != "" {
			return token, nil
		}
	}

	accessToken := strings.TrimSpace(account.GetCredential("access_token"))
	if accessToken == "" {
		return "", ErrRetiredGeminiOAuthAccount
	}
	expiresAt := account.GetCredentialAsTime("expires_at")
	if expiresAt == nil || !time.Now().Before(*expiresAt) {
		return "", ErrRetiredGeminiOAuthAccount
	}

	if p.tokenCache != nil {
		latestAccount, isStale := CheckTokenVersion(ctx, account, p.accountRepo)
		if isStale && latestAccount != nil {
			slog.Debug("gemini_token_version_stale_use_latest", "account_id", account.ID)
			accessToken = strings.TrimSpace(latestAccount.GetCredential("access_token"))
			if accessToken == "" {
				return "", ErrRetiredGeminiOAuthAccount
			}
		} else {
			ttl := 30 * time.Minute
			until := time.Until(*expiresAt)
			switch {
			case until > geminiTokenCacheSkew:
				ttl = until - geminiTokenCacheSkew
			case until > 0:
				ttl = until
			default:
				return "", ErrRetiredGeminiOAuthAccount
			}
			_ = p.tokenCache.SetAccessToken(ctx, cacheKey, accessToken, ttl)
		}
	}

	return accessToken, nil
}

func GeminiTokenCacheKey(account *Account) string {
	if account == nil {
		return "gemini:account:0"
	}
	projectID := strings.TrimSpace(account.GetCredential("project_id"))
	if projectID != "" {
		return "gemini:" + projectID
	}
	return "gemini:account:" + strconv.FormatInt(account.ID, 10)
}
