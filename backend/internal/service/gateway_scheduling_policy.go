package service

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/app/scheduling"
)

type gatewayQuotaPolicy struct {
	service *GatewayService
}

type gatewayModelCapabilityPolicy struct {
	service *GatewayService
}

var gatewayPlatformPolicy = scheduling.NewCandidatePolicy("gateway_platform", func(_ context.Context, account *Account, req scheduling.Request) bool {
	if account == nil {
		return false
	}
	if !req.AllowMixedPlatform {
		return account.Platform == req.Platform
	}
	return account.Platform == req.Platform || (account.Platform == PlatformAntigravity && account.IsMixedSchedulingEnabled())
})

func (p gatewayModelCapabilityPolicy) Name() string {
	return "model_capability"
}

func (p gatewayModelCapabilityPolicy) Allows(ctx context.Context, account *Account, req scheduling.Request) bool {
	return p.service != nil && account != nil &&
		(req.RequestedModel == "" || p.service.isModelSupportedByAccountWithContext(ctx, account, req.RequestedModel))
}

func (p gatewayQuotaPolicy) Name() string {
	return "quota"
}

func (p gatewayQuotaPolicy) Allows(_ context.Context, account *Account, _ scheduling.Request) bool {
	return p.service != nil && account != nil && p.service.accountPassesQuota(account)
}

func (s *GatewayService) gatewayLimitDecision(ctx context.Context, account *Account, sticky bool) scheduling.PolicyDecision {
	return scheduling.EvaluateCandidate(
		ctx,
		account,
		scheduling.Request{Sticky: sticky},
		gatewayQuotaPolicy{service: s},
	)
}

func (s *GatewayService) gatewayCandidatePolicies() []scheduling.CandidatePolicy {
	return []scheduling.CandidatePolicy{
		scheduling.NotExcludedPolicy,
		scheduling.SchedulablePolicy,
		gatewayPlatformPolicy,
		gatewayModelCapabilityPolicy{service: s},
		scheduling.SchedulableForModelPolicy,
		gatewayQuotaPolicy{service: s},
	}
}

func (s *GatewayService) evaluateGatewayCandidates(
	ctx context.Context,
	accounts []*Account,
	request scheduling.Request,
) scheduling.CandidateSetDecision {
	return scheduling.EvaluateCandidates(ctx, accounts, request, s.gatewayCandidatePolicies()...)
}

func (s *GatewayService) isAccountAllowedForPlatform(account *Account, platform string, useMixed bool) bool {
	return scheduling.EvaluateCandidate(
		context.Background(),
		account,
		scheduling.Request{Platform: platform, AllowMixedPlatform: useMixed},
		gatewayPlatformPolicy,
	).Allowed
}
