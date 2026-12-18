package service

import (
	"context"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/ports"
)

const (
	pricingCacheTTL      = 10 * time.Minute
	pricingCacheErrorTTL = 5 * time.Second // 读成本基失败时的短缓存
)

// ChannelRepository 模型注册表与定价管线的数据访问接口。
type ChannelRepository = ports.ChannelRepository

// ChannelService 模型注册表与定价管线服务（各组售价、推理档位、成本基、修饰因子）。
// 名称沿用历史：这些能力早期挂在「渠道」下；渠道实体（模型映射/限制/售价策略）已下线。
type ChannelService struct {
	repo ChannelRepository

	// 统一定价管线（L3 修饰因子 / L1 成本基）的进程内缓存。
	modifiersMu     sync.RWMutex
	modifiers       []domain.PriceModifier
	modifiersLoaded bool
	modifiersAtTime time.Time
	costsMu         sync.RWMutex
	costs           map[int64]*domain.PriceCost
	purchaseCosts   PurchaseCostResolver

	// 模型注册表推理档位配置缓存（按模型 ID，短 TTL）。
	reasoningCache modelReasoningCache
}

// NewChannelService 创建模型注册表与定价管线服务实例。
func NewChannelService(repo ChannelRepository) *ChannelService {
	return &ChannelService{repo: repo}
}

// ListPriceModifiers 返回启用的定价修饰因子（L3）。短 TTL 缓存，避免每请求查库。
func (s *ChannelService) ListPriceModifiers(ctx context.Context) []domain.PriceModifier {
	s.modifiersMu.RLock()
	if s.modifiersLoaded && time.Since(s.modifiersAtTime) < pricingCacheTTL {
		mods := s.modifiers
		s.modifiersMu.RUnlock()
		return mods
	}
	s.modifiersMu.RUnlock()

	if s.repo == nil {
		return nil
	}
	mods, err := s.repo.ListPriceModifiers(ctx)
	if err != nil {
		// 读不到因子时保持上一份快照：宁可按旧配置计费，也不要静默变成 1.0 倍。
		s.modifiersMu.RLock()
		stale := s.modifiers
		s.modifiersMu.RUnlock()
		return stale
	}
	s.modifiersMu.Lock()
	s.modifiers = mods
	s.modifiersLoaded = true
	s.modifiersAtTime = time.Now()
	s.modifiersMu.Unlock()
	return mods
}

// GetPriceCost 返回 L1 成本基（带进程内缓存）。
func (s *ChannelService) GetPriceCost(ctx context.Context, id int64) *domain.PriceCost {
	if id <= 0 {
		return nil
	}
	// 先读进程内缓存：成本基变更频率极低，未命中再回源。
	s.costsMu.RLock()
	if cached, ok := s.costs[id]; ok {
		s.costsMu.RUnlock()
		return cached
	}
	s.costsMu.RUnlock()

	if s.repo == nil {
		return nil
	}
	cost, err := s.repo.GetPriceCost(ctx, id)
	if err != nil || cost == nil {
		return nil
	}
	s.costsMu.Lock()
	if s.costs == nil {
		s.costs = make(map[int64]*domain.PriceCost)
	}
	s.costs[id] = cost
	s.costsMu.Unlock()
	return cost
}
