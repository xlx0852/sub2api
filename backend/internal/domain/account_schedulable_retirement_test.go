package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccountIsSchedulableForModel_RejectsRetiredSupply(t *testing.T) {
	for _, platform := range []string{PlatformAnthropic, PlatformGemini, PlatformAntigravity, PlatformOpenAI, PlatformGrok, PlatformKimi} {
		t.Run(platform, func(t *testing.T) {
			account := &Account{Platform: platform, Status: StatusActive, Schedulable: true}
			for _, typ := range []string{AccountTypeOAuth, AccountTypeSetupToken, " OAuth ", "SETUP-TOKEN", RetiredAccountTypeBedrock, AccountTypeServiceAccount} {
				account.Type = typ
				require.Error(t, account.RetiredSupplyError(), typ)
				require.False(t, account.IsSchedulable(), typ)
				require.False(t, account.IsSchedulableForModel("model"), typ)
				require.False(t, account.SupportsOpenAIImageCapability(OpenAIImagesCapabilityBasic), typ)
				require.False(t, account.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityAlphaSearch), typ)
			}
			for _, typ := range []string{AccountTypeAPIKey, AccountTypeUpstream} {
				account.Type = typ
				require.NoError(t, account.RetiredSupplyError())
				require.True(t, account.IsSchedulableForModel("model"), typ)
			}
		})
	}
}

func TestHistoricalShadowDoesNotInheritAPIKeyCapabilities(t *testing.T) {
	parentID := int64(42)
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true}
	require.True(t, account.SupportsOpenAIImageCapability(OpenAIImagesCapabilityNative))
	account.ParentAccountID = &parentID
	require.False(t, account.IsSchedulable())
	require.False(t, account.SupportsOpenAIImageCapability(OpenAIImagesCapabilityNative))
	require.False(t, account.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityChatCompletions))
}
