package dto

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUsageLogFromService_IncludesOpenAIWSMode(t *testing.T) {
	t.Parallel()

	wsPayloadBytes := int64(42 * 1024 * 1024)
	wsEventCount := 17
	wsLog := &service.UsageLog{
		RequestID:      "req_1",
		Model:          "gpt-5.3-codex",
		OpenAIWSMode:   true,
		WSPayloadBytes: &wsPayloadBytes,
		WSEventCount:   &wsEventCount,
	}
	httpLog := &service.UsageLog{
		RequestID:    "resp_1",
		Model:        "gpt-5.3-codex",
		OpenAIWSMode: false,
	}

	require.True(t, UsageLogFromService(wsLog).OpenAIWSMode)
	require.False(t, UsageLogFromService(httpLog).OpenAIWSMode)
	require.True(t, UsageLogFromServiceAdmin(wsLog).OpenAIWSMode)
	require.False(t, UsageLogFromServiceAdmin(httpLog).OpenAIWSMode)
	require.Equal(t, wsPayloadBytes, *UsageLogFromService(wsLog).WSPayloadBytes)
	require.Equal(t, wsEventCount, *UsageLogFromServiceAdmin(wsLog).WSEventCount)
}

func TestUsageLogFromService_PrefersRequestTypeForLegacyFields(t *testing.T) {
	t.Parallel()

	log := &service.UsageLog{
		RequestID:    "req_2",
		Model:        "gpt-5.3-codex",
		RequestType:  service.RequestTypeWSV2,
		Stream:       false,
		OpenAIWSMode: false,
	}

	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)

	require.Equal(t, "ws_v2", userDTO.RequestType)
	require.True(t, userDTO.Stream)
	require.True(t, userDTO.OpenAIWSMode)
	require.Equal(t, "ws_v2", adminDTO.RequestType)
	require.True(t, adminDTO.Stream)
	require.True(t, adminDTO.OpenAIWSMode)
}

func TestUsageCleanupTaskFromService_RequestTypeMapping(t *testing.T) {
	t.Parallel()

	requestType := int16(service.RequestTypeStream)
	task := &service.UsageCleanupTask{
		ID:     1,
		Status: service.UsageCleanupStatusPending,
		Filters: service.UsageCleanupFilters{
			RequestType: &requestType,
		},
	}

	dtoTask := UsageCleanupTaskFromService(task)
	require.NotNil(t, dtoTask)
	require.NotNil(t, dtoTask.Filters.RequestType)
	require.Equal(t, "stream", *dtoTask.Filters.RequestType)
}

func TestRequestTypeStringPtrNil(t *testing.T) {
	t.Parallel()
	require.Nil(t, requestTypeStringPtr(nil))
}

func TestUsageLogFromService_IncludesServiceTierForUserAndAdmin(t *testing.T) {
	t.Parallel()

	serviceTier := "priority"
	inboundEndpoint := "/v1/chat/completions"
	upstreamEndpoint := "/v1/responses"
	log := &service.UsageLog{
		RequestID:             "req_3",
		Model:                 "gpt-5.4",
		ServiceTier:           &serviceTier,
		InboundEndpoint:       &inboundEndpoint,
		UpstreamEndpoint:      &upstreamEndpoint,
		AccountRateMultiplier: f64Ptr(1.5),
	}

	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)

	require.NotNil(t, userDTO.ServiceTier)
	require.Equal(t, serviceTier, *userDTO.ServiceTier)
	require.NotNil(t, userDTO.InboundEndpoint)
	require.Equal(t, inboundEndpoint, *userDTO.InboundEndpoint)
	require.Nil(t, userDTO.UpstreamEndpoint)
	require.NotNil(t, adminDTO.ServiceTier)
	require.Equal(t, serviceTier, *adminDTO.ServiceTier)
	require.NotNil(t, adminDTO.InboundEndpoint)
	require.Equal(t, inboundEndpoint, *adminDTO.InboundEndpoint)
	require.NotNil(t, adminDTO.UpstreamEndpoint)
	require.Equal(t, upstreamEndpoint, *adminDTO.UpstreamEndpoint)
	require.NotNil(t, adminDTO.AccountRateMultiplier)
	require.InDelta(t, 1.5, *adminDTO.AccountRateMultiplier, 1e-12)
}

func TestUsageLogFromService_UsesRequestedModelAndKeepsUpstreamAdminOnly(t *testing.T) {
	t.Parallel()

	upstreamModel := "claude-sonnet-4-20250514"
	log := &service.UsageLog{
		RequestID:      "req_4",
		Model:          upstreamModel,
		RequestedModel: "claude-sonnet-4",
		UpstreamModel:  &upstreamModel,
	}

	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)

	require.Equal(t, "claude-sonnet-4", userDTO.Model)
	require.Equal(t, "claude-sonnet-4", adminDTO.Model)

	userJSON, err := json.Marshal(userDTO)
	require.NoError(t, err)
	require.NotContains(t, string(userJSON), "upstream_model")

	adminJSON, err := json.Marshal(adminDTO)
	require.NoError(t, err)
	require.Contains(t, string(adminJSON), `"upstream_model":"claude-sonnet-4-20250514"`)
}

func TestUsageLogFromService_KeepsUserBillingAndIPWithoutAdminCostFields(t *testing.T) {
	t.Parallel()

	ipAddress := "203.0.113.10"
	accountRateMultiplier := 1.5
	accountStatsCost := 0.21
	log := &service.UsageLog{
		RequestID:             "req_user_visible_billing",
		Model:                 "gpt-5.4",
		InputCost:             0.01,
		OutputCost:            0.02,
		CacheCreationCost:     0.03,
		CacheReadCost:         0.04,
		TotalCost:             0.10,
		ActualCost:            0.08,
		RateMultiplier:        0.8,
		IPAddress:             &ipAddress,
		AccountRateMultiplier: &accountRateMultiplier,
		AccountStatsCost:      &accountStatsCost,
	}

	userDTO := UsageLogFromService(log)
	require.Equal(t, 0.01, userDTO.InputCost)
	require.Equal(t, 0.02, userDTO.OutputCost)
	require.Equal(t, 0.03, userDTO.CacheCreationCost)
	require.Equal(t, 0.04, userDTO.CacheReadCost)
	require.Equal(t, 0.10, userDTO.TotalCost)
	require.Equal(t, 0.08, userDTO.ActualCost)
	require.Equal(t, 0.8, userDTO.RateMultiplier)
	require.NotNil(t, userDTO.IPAddress)
	require.Equal(t, ipAddress, *userDTO.IPAddress)

	userJSON, err := json.Marshal(userDTO)
	require.NoError(t, err)
	require.NotContains(t, string(userJSON), "account_rate_multiplier")
	require.NotContains(t, string(userJSON), "account_stats_cost")
	require.NotContains(t, string(userJSON), "account_cost")
}

func TestUsageLogFromService_FallsBackToLegacyModelWhenRequestedModelMissing(t *testing.T) {
	t.Parallel()

	log := &service.UsageLog{
		RequestID: "req_legacy",
		Model:     "claude-3",
	}

	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)

	require.Equal(t, "claude-3", userDTO.Model)
	require.Equal(t, "claude-3", adminDTO.Model)
}

func TestUsageLogFromService_IncludesImageBillingMetadataForUserAndAdmin(t *testing.T) {
	t.Parallel()

	imageSize := "4K"
	inputSize := "1024x1024"
	outputSize := "3840x2160"
	source := "output"
	log := &service.UsageLog{
		RequestID:          "req_image_metadata",
		Model:              "gpt-image-2",
		ImageCount:         2,
		ImageSize:          &imageSize,
		ImageInputSize:     &inputSize,
		ImageOutputSize:    &outputSize,
		ImageSizeSource:    &source,
		ImageSizeBreakdown: map[string]int{"4K": 2},
	}

	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)

	for _, got := range []*UsageLog{userDTO, &adminDTO.UsageLog} {
		require.Equal(t, 2, got.ImageCount)
		require.NotNil(t, got.ImageSize)
		require.Equal(t, imageSize, *got.ImageSize)
		require.NotNil(t, got.ImageInputSize)
		require.Equal(t, inputSize, *got.ImageInputSize)
		require.NotNil(t, got.ImageOutputSize)
		require.Equal(t, outputSize, *got.ImageOutputSize)
		require.NotNil(t, got.ImageSizeSource)
		require.Equal(t, source, *got.ImageSizeSource)
		require.Equal(t, map[string]int{"4K": 2}, got.ImageSizeBreakdown)
	}
}

func TestUsageLogFromService_PreservesHistoricalMissingImageSize(t *testing.T) {
	t.Parallel()

	log := &service.UsageLog{
		RequestID:  "req_legacy_image_missing_size",
		Model:      "gpt-image-2",
		ImageCount: 1,
		ImageSize:  nil,
	}

	dto := UsageLogFromService(log)
	require.Equal(t, 1, dto.ImageCount)
	require.Nil(t, dto.ImageSize)
	require.Nil(t, dto.ImageInputSize)
	require.Nil(t, dto.ImageOutputSize)
	require.Nil(t, dto.ImageSizeSource)
	require.Nil(t, dto.ImageSizeBreakdown)

	body, err := json.Marshal(dto)
	require.NoError(t, err)
	require.Contains(t, string(body), `"image_size":null`)
	require.NotContains(t, string(body), `"image_size":"2K"`)
}

func TestUsageLogFromService_CacheHitRateAndSavedCost(t *testing.T) {
	t.Parallel()

	log := &service.UsageLog{
		RequestID:         "req_cache_hit",
		Model:             "claude-sonnet-4",
		InputTokens:       1000,
		OutputTokens:      500,
		CacheReadTokens:   45800,
		CacheReadCost:     0.001374,
		InputCost:         0.003,
		CacheCreationCost: 0,
	}

	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)

	// 命中率 = 45800 / (1000 + 45800) * 100
	require.NotNil(t, userDTO.CacheHitRate)
	require.InDelta(t, 97.8641, *userDTO.CacheHitRate, 1e-3)
	require.NotNil(t, adminDTO.CacheHitRate)
	require.InDelta(t, 97.8641, *adminDTO.CacheHitRate, 1e-3)

	// 节省 = 45800/1000 * 0.003 - 0.001374 = 0.1374 - 0.001374
	require.NotNil(t, userDTO.CacheSavedCost)
	require.InDelta(t, 0.136026, *userDTO.CacheSavedCost, 1e-9)

	body, err := json.Marshal(userDTO)
	require.NoError(t, err)
	require.Contains(t, string(body), `"cache_hit_rate":`)
	require.Contains(t, string(body), `"cache_saved_cost":`)
}

func TestUsageLogFromService_CacheHitRateNilWithoutCacheRead(t *testing.T) {
	t.Parallel()

	log := &service.UsageLog{
		RequestID:    "req_no_cache",
		Model:        "gpt-5.4",
		InputTokens:  2000,
		OutputTokens: 300,
		InputCost:    0.01,
	}

	userDTO := UsageLogFromService(log)
	require.Nil(t, userDTO.CacheHitRate)
	require.Nil(t, userDTO.CacheSavedCost)

	body, err := json.Marshal(userDTO)
	require.NoError(t, err)
	require.NotContains(t, string(body), "cache_hit_rate")
	require.NotContains(t, string(body), "cache_saved_cost")
}

func TestUsageLogFromService_CacheHitRateNilForImageBilling(t *testing.T) {
	t.Parallel()

	imageMode := string(service.BillingModeImage)
	log := &service.UsageLog{
		RequestID:       "req_image_cache",
		Model:           "gpt-image-2",
		BillingMode:     &imageMode,
		ImageCount:      1,
		InputTokens:     1000,
		CacheReadTokens: 5000,
		InputCost:       0.01,
	}

	require.Nil(t, UsageLogFromService(log).CacheHitRate)
	require.Nil(t, UsageLogFromService(log).CacheSavedCost)
}

func TestUsageLogFromService_CacheSavedCostNilWhenNoInputPrice(t *testing.T) {
	t.Parallel()

	// 纯缓存命中单（input_tokens = 0）：命中率可算，节省无法推算输入单价
	log := &service.UsageLog{
		RequestID:       "req_pure_cache",
		Model:           "claude-sonnet-4",
		InputTokens:     0,
		CacheReadTokens: 45800,
		CacheReadCost:   0.001,
	}

	dto := UsageLogFromService(log)
	require.NotNil(t, dto.CacheHitRate)
	require.InDelta(t, 100.0, *dto.CacheHitRate, 1e-9)
	require.Nil(t, dto.CacheSavedCost)
}

func TestUsageLogFromService_CacheSavedCostNilWhenNegative(t *testing.T) {
	t.Parallel()

	// 缓存读费高于按输入单价折算的金额（异常定价）时不显示节省
	log := &service.UsageLog{
		RequestID:       "req_negative_saved",
		Model:           "claude-sonnet-4",
		InputTokens:     1000,
		CacheReadTokens: 1000,
		InputCost:       0.001,
		CacheReadCost:   0.01,
	}

	dto := UsageLogFromService(log)
	require.NotNil(t, dto.CacheHitRate)
	require.Nil(t, dto.CacheSavedCost)
}

func TestUsageLogFromService_IncludesFirstOutputStages(t *testing.T) {
	t.Parallel()

	pre := 285
	upstream := 26510
	total := 50810
	log := &service.UsageLog{
		RequestID: "req_stages",
		FirstOutputStages: &domain.FirstOutputStages{
			GatewayPreUpstreamMs:      &pre,
			UpstreamFirstOutputMs:     &upstream,
			GatewayFirstOutputTotalMs: &total,
		},
	}

	user := UsageLogFromService(log)
	admin := UsageLogFromServiceAdmin(log)
	require.Equal(t, pre, *user.FirstOutputStages.GatewayPreUpstreamMs)
	require.Equal(t, upstream, *admin.FirstOutputStages.UpstreamFirstOutputMs)
	require.Equal(t, total, *admin.FirstOutputStages.GatewayFirstOutputTotalMs)
}

func TestUsageLogFromService_OmitsMissingFirstOutputStages(t *testing.T) {
	t.Parallel()

	user := UsageLogFromService(&service.UsageLog{RequestID: "req_legacy"})
	require.Nil(t, user.FirstOutputStages)
}

func f64Ptr(value float64) *float64 {
	return &value
}

func TestUsageLogFromServiceAdmin_IncludesPricingEconomicsOnlyForAdmin(t *testing.T) {
	t.Parallel()

	purchaseCurrency := "USD"
	sales := 0.12
	purchase := 0.03
	fxRate := 7.0
	profit := 0.09
	log := &service.UsageLog{
		RequestID:        "req_p0_economics",
		Model:            "gpt-5.4",
		TotalCost:        0.10,
		ActualCost:       0.08,
		SalesCost:        &sales,
		PurchaseCost:     &purchase,
		PurchaseCurrency: &purchaseCurrency,
		PurchaseFxRate:   &fxRate,
		GrossProfit:      &profit,
	}

	userJSON, err := json.Marshal(UsageLogFromService(log))
	require.NoError(t, err)
	require.NotContains(t, string(userJSON), "purchase_cost")
	require.NotContains(t, string(userJSON), "gross_profit")
	require.NotContains(t, string(userJSON), "sales_cost")

	admin := UsageLogFromServiceAdmin(log)
	require.NotNil(t, admin.SalesCost)
	require.Equal(t, sales, *admin.SalesCost)
	require.NotNil(t, admin.PurchaseCost)
	require.Equal(t, purchase, *admin.PurchaseCost)
	require.NotNil(t, admin.PurchaseCurrency)
	require.Equal(t, purchaseCurrency, *admin.PurchaseCurrency)
	require.NotNil(t, admin.PurchaseFxRate)
	require.Equal(t, fxRate, *admin.PurchaseFxRate)
	require.NotNil(t, admin.GrossProfit)
	require.Equal(t, profit, *admin.GrossProfit)

	adminJSON, err := json.Marshal(admin)
	require.NoError(t, err)
	require.Contains(t, string(adminJSON), `"purchase_cost":0.03`)
	require.Contains(t, string(adminJSON), `"gross_profit":0.09`)
}
