//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

// 分组售价来源只看 model_prices 的分组专属行：有行 → policy + 示例价，无行 → official。
func TestListGroupSellPriceSources(t *testing.T) {
	input := 1.25e-6
	svc := NewChannelService(&mockChannelRepository{
		listGroupModelPriceStatsFn: func(_ context.Context, groupIDs []int64) (map[int64]domain.GroupModelPriceStat, error) {
			require.Equal(t, []int64{4, 23}, groupIDs)
			return map[int64]domain.GroupModelPriceStat{
				4: {Count: 3, SampleModels: []string{"gpt-a", "gpt-b", "gpt-c"},
					ExampleModel: "gpt-a", ExampleInput: &input, ExampleCurrency: "USD", ExamplePriceMode: "official", ExampleMultiplier: 2},
			}, nil
		},
	})

	out, err := svc.ListGroupSellPriceSources(context.Background(), []int64{4, 23})
	require.NoError(t, err)

	require.Equal(t, SellPriceSourceGroup, out[4].Source)
	require.True(t, out[4].Effective)
	require.Equal(t, 3, out[4].ModelCount)
	require.Equal(t, "gpt-a", out[4].ExampleModel)
	require.NotNil(t, out[4].ExampleSellInput)
	require.InDelta(t, 1.25, *out[4].ExampleSellInput, 1e-12, "示例价按每百万 token 展示")
	require.Equal(t, float64(2), out[4].ExampleMultiplier)

	require.Equal(t, GroupSellPriceSource{Source: SellPriceSourceOfficial}, out[23])
}

func TestListGroupSellPriceSources_EmptyInput(t *testing.T) {
	svc := NewChannelService(&mockChannelRepository{})
	out, err := svc.ListGroupSellPriceSources(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, out)
}
