//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccountConcurrencyRejectsRetiredGrokSupply(t *testing.T) {
	for _, typ := range []string{AccountTypeOAuth, AccountTypeSetupToken} {
		_, err := (&adminServiceImpl{}).CreateAccount(context.Background(), &CreateAccountInput{Platform: PlatformGrok, Type: typ})
		require.ErrorIs(t, err, ErrRetiredOAuthAccount)
	}
}

func TestAccountConcurrencyPreservesExplicitValues(t *testing.T) {
	for _, platform := range []string{PlatformGrok, PlatformOpenAI} {
		repo := &updateAccountCredsRepoStub{account: &Account{ID: 42, Platform: platform, Type: AccountTypeAPIKey, Concurrency: 3}}
		svc := &adminServiceImpl{accountRepo: repo}
		for _, limit := range []int{50, 2, 0} {
			updated, err := svc.UpdateAccount(context.Background(), 42, &UpdateAccountInput{Concurrency: &limit})
			require.NoError(t, err)
			require.Equal(t, limit, updated.Concurrency)
		}
	}
}
