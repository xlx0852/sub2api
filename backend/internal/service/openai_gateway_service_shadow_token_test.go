package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetAccessTokenRejectsRetiredSupply(t *testing.T) {
	parentID := int64(100)
	svc := &OpenAIGatewayService{}
	for _, account := range []*Account{
		{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, ParentAccountID: &parentID},
		{Platform: PlatformOpenAI, Type: "oauth"},
		{Platform: PlatformOpenAI, Type: "oauth", Extra: map[string]any{"external_bridge": true}},
	} {
		account.Credentials = map[string]any{"api_key": "test-key"}
		token, tokenType, err := svc.GetAccessToken(context.Background(), account)
		require.Error(t, err)
		require.Empty(t, token)
		require.Empty(t, tokenType)
	}
}
