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
