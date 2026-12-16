package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenAIRetiredShadowNotSchedulable(t *testing.T) {
	parentID := int64(100)
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true}
	require.True(t, account.IsSchedulable())
	account.ParentAccountID = &parentID
	require.False(t, account.IsSchedulable())
}
