package service

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// PurchaseCostResolver 仅在结算时按模型匹配报价，不在准入时查成本表。
// 按 ID 的缓存可能只加载过部分供应商，不能用它判断报价是否唯一。
type PurchaseCostResolver struct {
	mu      sync.Mutex
	rows    []domain.PriceCost
	expires time.Time
	failed  bool
}

func (r *PurchaseCostResolver) invalidate() {
	r.mu.Lock()
	r.expires = time.Time{}
	r.mu.Unlock()
}

func (r *PurchaseCostResolver) list(ctx context.Context, s *ChannelService) ([]domain.PriceCost, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if time.Now().Before(r.expires) {
		return r.rows, !r.failed
	}
	// 合并并发刷新。成本不可用时短暂退避，不使用过期报价。
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	rows, err := s.ListPriceCosts(ctx)
	if err != nil {
		r.rows, r.failed, r.expires = nil, true, time.Now().Add(pricingCacheErrorTTL)
		return nil, false
	}
	r.rows, r.failed, r.expires = rows, false, time.Now().Add(time.Minute)
	return rows, true
}

func (r *PurchaseCostResolver) resolve(ctx context.Context, s *ChannelService, model string, id *int64) (*domain.PriceCost, string) {
	if ctx == nil {
		ctx = context.Background()
	}
	if id != nil {
		// 显式绑定失效不能退回其他供应商的同名报价。
		ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		if cost := s.GetPriceCost(ctx, *id); cost != nil && cost.ID == *id {
			return cost, "cost_id"
		}
		return nil, "missing_cost_id"
	}
	rows, ok := r.list(ctx, s)
	if !ok {
		return nil, "lookup_failed"
	}
	return matchPurchaseCost(rows, model)
}

func matchPurchaseCost(rows []domain.PriceCost, model string) (*domain.PriceCost, string) {
	model = strings.ToLower(strings.TrimSpace(model))
	if model == "" {
		return nil, "missing"
	}
	var best *domain.PriceCost
	bestRank, ambiguous := -1, false
	for i := range rows {
		pattern := strings.ToLower(strings.TrimSpace(rows[i].ModelPattern))
		if pattern == "" || !domain.MatchModelPattern(pattern, model) {
			continue
		}
		// 精确命中优先于最长前缀，等价候选不能按数据库顺序选供应商。
		rank := len(model) + 1
		if strings.HasSuffix(pattern, "*") {
			rank = len(pattern) - 1
		}
		if rank > bestRank {
			best, bestRank, ambiguous = &rows[i], rank, false
		} else if rank == bestRank {
			ambiguous = true
		}
	}
	if ambiguous {
		return nil, "ambiguous"
	}
	if best == nil {
		return nil, "missing"
	}
	return best, "model_pattern"
}
