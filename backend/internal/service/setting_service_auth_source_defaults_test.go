//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type authSourceDefaultsRepoStub struct {
	values  map[string]string
	updates map[string]string
}

func (s *authSourceDefaultsRepoStub) Get(ctx context.Context, key string) (*Setting, error) {
	panic("unexpected Get call")
}

func (s *authSourceDefaultsRepoStub) GetValue(ctx context.Context, key string) (string, error) {
	panic("unexpected GetValue call")
}

func (s *authSourceDefaultsRepoStub) Set(ctx context.Context, key, value string) error {
	panic("unexpected Set call")
}

func (s *authSourceDefaultsRepoStub) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, key := range keys {
		if value, ok := s.values[key]; ok {
			out[key] = value
		}
	}
	return out, nil
}

func (s *authSourceDefaultsRepoStub) SetMultiple(ctx context.Context, settings map[string]string) error {
	s.updates = make(map[string]string, len(settings))
	for key, value := range settings {
		s.updates[key] = value
		if s.values == nil {
			s.values = map[string]string{}
		}
		s.values[key] = value
	}
	return nil
}

func (s *authSourceDefaultsRepoStub) GetAll(ctx context.Context) (map[string]string, error) {
	panic("unexpected GetAll call")
}

func (s *authSourceDefaultsRepoStub) Delete(ctx context.Context, key string) error {
	panic("unexpected Delete call")
}

func TestSettingService_GetAuthSourceDefaultSettings_ParsesValuesAndDefaults(t *testing.T) {
	repo := &authSourceDefaultsRepoStub{
		values: map[string]string{
			SettingKeyAuthSourceDefaultEmailBalance:          "12.5",
			SettingKeyAuthSourceDefaultEmailConcurrency:      "7",
			SettingKeyAuthSourceDefaultEmailGrantOnSignup:    "false",
			SettingKeyAuthSourceDefaultEmailGrantOnFirstBind: "true",
			SettingKeyAuthSourcePlatformQuotas("email"):      `{"openai":{"daily":1.5,"weekly":null,"monthly":20}}`,
		},
	}
	svc := NewSettingService(repo, &config.Config{})

	got, err := svc.GetAuthSourceDefaultSettings(context.Background())
	require.NoError(t, err)
	require.Equal(t, 12.5, got.Email.Balance)
	require.Equal(t, 7, got.Email.Concurrency)
	require.False(t, got.Email.GrantOnSignup)
	require.True(t, got.Email.GrantOnFirstBind)
	require.NotNil(t, got.Email.PlatformQuotas["openai"])
	require.Equal(t, 1.5, *got.Email.PlatformQuotas["openai"].DailyLimitUSD)
	require.Equal(t, 20.0, *got.Email.PlatformQuotas["openai"].MonthlyLimitUSD)
}

func TestSettingService_UpdateAuthSourceDefaultSettings_PersistsEmailKeys(t *testing.T) {
	repo := &authSourceDefaultsRepoStub{}
	svc := NewSettingService(repo, &config.Config{})
	monthly := 25.0

	err := svc.UpdateAuthSourceDefaultSettings(context.Background(), &AuthSourceDefaultSettings{
		Email: ProviderDefaultGrantSettings{
			Balance:          1.25,
			Concurrency:      3,
			GrantOnSignup:    false,
			GrantOnFirstBind: true,
			PlatformQuotas: map[string]*DefaultPlatformQuotaSetting{
				"anthropic": {MonthlyLimitUSD: &monthly},
			},
		},
	})
	require.NoError(t, err)
	require.Equal(t, "1.25000000", repo.updates[SettingKeyAuthSourceDefaultEmailBalance])
	require.Equal(t, "3", repo.updates[SettingKeyAuthSourceDefaultEmailConcurrency])
	require.Equal(t, "false", repo.updates[SettingKeyAuthSourceDefaultEmailGrantOnSignup])
	require.Equal(t, "true", repo.updates[SettingKeyAuthSourceDefaultEmailGrantOnFirstBind])

	var got map[string]*DefaultPlatformQuotaSetting
	require.NoError(t, json.Unmarshal([]byte(repo.updates[SettingKeyAuthSourcePlatformQuotas("email")]), &got))
	require.Equal(t, 25.0, *got["anthropic"].MonthlyLimitUSD)
	require.Len(t, repo.updates, 5)
}
