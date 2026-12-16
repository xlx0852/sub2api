package service

import "github.com/Wei-Shaw/sub2api/internal/domain"

const (
	OpenAICompactModeAuto     = domain.OpenAICompactModeAuto
	OpenAICompactModeForceOn  = domain.OpenAICompactModeForceOn
	OpenAICompactModeForceOff = domain.OpenAICompactModeForceOff

	openAIAuthModeCredentialKey        = domain.OpenAIAuthModeCredentialKey
	openAIAuthModeLegacyCredentialKey  = domain.OpenAIAuthModeLegacyCredentialKey
	openAILongContextBillingEnabledKey = domain.OpenAILongContextBillingEnabledKey
)

func isOpenAIPersonalAccessTokenAuthMode(value string) bool {
	return domain.IsOpenAIPersonalAccessTokenAuthMode(value)
}

func matchModelPattern(pattern, model string) bool {
	return domain.MatchModelPattern(pattern, model)
}

func parseMinutes(hhmm string) (int, bool) {
	return domain.ParseMinutes(hhmm)
}
