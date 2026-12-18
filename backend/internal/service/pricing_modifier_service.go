package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// L3 修饰因子（price_modifiers）的后台管理。
// 修饰因子只在统一管线里按 scope 顺序生效，保存即清缓存。

// ErrInvalidPriceModifier 表示修饰因子字段不合法。
var ErrInvalidPriceModifier = infraerrors.BadRequest("INVALID_PRICE_MODIFIER", "invalid price modifier")

// ListAllPriceModifiers 返回全部修饰因子（含禁用，管理后台用）。
func (s *ChannelService) ListAllPriceModifiers(ctx context.Context) ([]domain.PriceModifier, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.ListAllPriceModifiers(ctx)
}

// UpsertPriceModifier 校验并写入一条修饰因子，随后使热路径缓存失效。
func (s *ChannelService) UpsertPriceModifier(ctx context.Context, m *domain.PriceModifier) (*domain.PriceModifier, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("%w: repository unavailable", ErrInvalidInput)
	}
	if m == nil {
		return nil, ErrInvalidPriceModifier
	}
	if err := normalizeAndValidatePriceModifier(m); err != nil {
		return nil, err
	}
	saved, err := s.repo.UpsertPriceModifier(ctx, m)
	if err != nil {
		return nil, err
	}
	s.invalidatePriceModifierCache()
	return saved, nil
}

// DeletePriceModifier 删除一条修饰因子并使热路径缓存失效。
func (s *ChannelService) DeletePriceModifier(ctx context.Context, id int64) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("%w: repository unavailable", ErrInvalidInput)
	}
	if id <= 0 {
		return ErrInvalidPriceModifier
	}
	if err := s.repo.DeletePriceModifier(ctx, id); err != nil {
		return err
	}
	s.invalidatePriceModifierCache()
	return nil
}

// normalizeAndValidatePriceModifier 收敛 scope/kind/when_mode 并校验时间窗与倍率。
func normalizeAndValidatePriceModifier(m *domain.PriceModifier) error {
	m.Scope = domain.PriceModifierScope(strings.ToLower(strings.TrimSpace(string(m.Scope))))
	switch m.Scope {
	case domain.ModifierScopeVendorTime, domain.ModifierScopeRequestTier, domain.ModifierScopeGroupTime:
	default:
		return fmt.Errorf("%w: scope must be vendor_time, request_tier or group_time", ErrInvalidPriceModifier)
	}
	m.Target = strings.TrimSpace(m.Target)
	if m.Scope == domain.ModifierScopeGroupTime {
		if m.Target == "" {
			return fmt.Errorf("%w: group_time requires a group id as target", ErrInvalidPriceModifier)
		}
	} else if m.Target == "" {
		m.Target = "*"
	}

	m.Kind = strings.ToLower(strings.TrimSpace(m.Kind))
	if m.Kind == "" {
		if m.Scope == domain.ModifierScopeRequestTier {
			m.Kind = "tier"
		} else {
			m.Kind = "window"
		}
	}
	switch m.Kind {
	case "window", "tier":
	default:
		return fmt.Errorf("%w: kind must be window or tier", ErrInvalidPriceModifier)
	}

	m.WhenMode = strings.ToLower(strings.TrimSpace(m.WhenMode))
	if m.WhenMode == "" {
		m.WhenMode = "inside"
	}
	switch m.WhenMode {
	case "inside", "outside":
	default:
		return fmt.Errorf("%w: when_mode must be inside or outside", ErrInvalidPriceModifier)
	}

	m.WindowStart = strings.TrimSpace(m.WindowStart)
	m.WindowEnd = strings.TrimSpace(m.WindowEnd)
	if (m.WindowStart == "") != (m.WindowEnd == "") {
		return fmt.Errorf("%w: window_start and window_end must both be set or both empty", ErrInvalidPriceModifier)
	}
	if m.WindowStart != "" {
		if _, ok := domain.ParseMinutes(m.WindowStart); !ok {
			return fmt.Errorf("%w: window_start must be HH:MM", ErrInvalidPriceModifier)
		}
		if _, ok := domain.ParseMinutes(m.WindowEnd); !ok {
			return fmt.Errorf("%w: window_end must be HH:MM", ErrInvalidPriceModifier)
		}
	} else {
		m.TZ = strings.TrimSpace(m.TZ)
		if m.TZ == "" {
			m.TZ = "UTC"
		}
	}
	if m.TZ == "" {
		m.TZ = "UTC"
	}

	m.TierValue = strings.TrimSpace(m.TierValue)
	if m.Scope == domain.ModifierScopeRequestTier && m.Kind == "tier" && m.TierValue == "" {
		return fmt.Errorf("%w: request_tier requires tier_value", ErrInvalidPriceModifier)
	}

	seenDay := make(map[int]struct{}, len(m.Weekdays))
	days := make([]int, 0, len(m.Weekdays))
	for _, d := range m.Weekdays {
		if d < 0 || d > 6 {
			return fmt.Errorf("%w: weekdays must be 0..6", ErrInvalidPriceModifier)
		}
		if _, ok := seenDay[d]; ok {
			continue
		}
		seenDay[d] = struct{}{}
		days = append(days, d)
	}
	m.Weekdays = days

	if math.IsNaN(m.Multiplier) || math.IsInf(m.Multiplier, 0) || m.Multiplier < 0 || m.Multiplier > 1000 {
		return fmt.Errorf("%w: multiplier must be within 0..1000", ErrInvalidPriceModifier)
	}
	if m.Priority <= 0 {
		m.Priority = 100
	}
	return nil
}

func (s *ChannelService) invalidatePriceModifierCache() {
	s.modifiersMu.Lock()
	s.modifiersLoaded = false
	s.modifiersAtTime = time.Time{}
	s.modifiers = nil
	s.modifiersMu.Unlock()
}
