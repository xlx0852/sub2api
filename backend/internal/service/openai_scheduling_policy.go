package service

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/app/scheduling"
)

type openAIRuntimePolicy struct {
	service *OpenAIGatewayService
}

func (p openAIRuntimePolicy) Name() string {
	return "runtime_block"
}

func (p openAIRuntimePolicy) Allows(_ context.Context, account *Account, _ scheduling.Request) bool {
	return p.service != nil && account != nil && !p.service.isOpenAIAccountRuntimeBlocked(account)
}

type openAIUpstreamChannelPolicy struct {
	service *OpenAIGatewayService
}

func (p openAIUpstreamChannelPolicy) Name() string {
	return "upstream_channel"
}

func (p openAIUpstreamChannelPolicy) Allows(ctx context.Context, account *Account, req scheduling.Request) bool {
	if p.service == nil || account == nil {
		return false
	}
	if req.GroupID == nil || !p.service.needsUpstreamChannelRestrictionCheck(ctx, req.GroupID) {
		return true
	}
	return !p.service.isUpstreamModelRestrictedByChannel(ctx, *req.GroupID, account, req.RequestedModel, req.RequireCompact)
}

var openAIAllCapabilitiesPolicy = scheduling.NewCandidatePolicy("all_capabilities", func(_ context.Context, account *Account, req scheduling.Request) bool {
	return accountSupportsOpenAICapabilities(
		account,
		OpenAIEndpointCapability(req.RequiredCapability),
		OpenAIImagesCapability(req.RequiredImageCapability),
	)
})

func openAICandidatePolicyRequest(req OpenAIAccountScheduleRequest) scheduling.Request {
	return scheduling.Request{
		Platform:                normalizeOpenAICompatiblePlatform(req.Platform),
		RequestedModel:          req.RequestedModel,
		GroupID:                 req.GroupID,
		ExcludedIDs:             req.ExcludedIDs,
		RequireCompact:          req.RequireCompact,
		RequiredCapability:      string(req.RequiredCapability),
		RequiredImageCapability: string(req.RequiredImageCapability),
	}
}
