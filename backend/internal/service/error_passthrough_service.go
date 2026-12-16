package service

import (
	"context"
	"strings"
	"sync"

	"github.com/Wei-Shaw/sub2api/internal/model"
)

// ErrorPassthroughRepository defines data access for error passthrough rules (retired).
type ErrorPassthroughRepository interface{}

// ErrorPassthroughCache defines cache access for error passthrough rules (retired).
type ErrorPassthroughCache interface{}

type cachedPassthroughRule struct {
	*model.ErrorPassthroughRule
	lowerKeywords  []string
	lowerPlatforms []string
	errorCodeSet   map[int]struct{}
}

// ErrorPassthroughService 错误透传规则服务（规则已退役，保留空实现以保持网关调用路径稳定）。
type ErrorPassthroughService struct {
	localCache   []*cachedPassthroughRule
	localCacheMu sync.RWMutex
}

// NewErrorPassthroughService creates the retired error passthrough service.
func NewErrorPassthroughService(_ ErrorPassthroughRepository, _ ErrorPassthroughCache) *ErrorPassthroughService {
	return &ErrorPassthroughService{}
}

func (s *ErrorPassthroughService) List(context.Context) ([]*model.ErrorPassthroughRule, error) {
	return []*model.ErrorPassthroughRule{}, nil
}

func (s *ErrorPassthroughService) GetByID(context.Context, int64) (*model.ErrorPassthroughRule, error) {
	return nil, nil
}

func (s *ErrorPassthroughService) setLocalCache(rules []*model.ErrorPassthroughRule) {
	s.localCacheMu.Lock()
	defer s.localCacheMu.Unlock()
	now := make([]*cachedPassthroughRule, 0, len(rules))
	for _, rule := range rules {
		if rule == nil {
			continue
		}
		now = append(now, &cachedPassthroughRule{
			ErrorPassthroughRule: rule,
			lowerKeywords:        rule.Keywords,
			lowerPlatforms:       rule.Platforms,
			errorCodeSet:         map[int]struct{}{},
		})
	}
	s.localCache = now
}

func (s *ErrorPassthroughService) MatchRule(platform string, statusCode int, body []byte) *model.ErrorPassthroughRule {
	s.localCacheMu.RLock()
	defer s.localCacheMu.RUnlock()
	lowerPlatform := strings.ToLower(platform)
	bodyLower := strings.ToLower(string(body))
	for _, rule := range s.localCache {
		if rule == nil || !rule.Enabled {
			continue
		}
		if len(rule.lowerPlatforms) > 0 {
			ok := false
			for _, p := range rule.lowerPlatforms {
				if strings.ToLower(p) == lowerPlatform || p == "*" {
					ok = true
					break
				}
			}
			if !ok {
				continue
			}
		}
		codeMatch := len(rule.ErrorCodes) == 0
		for _, code := range rule.ErrorCodes {
			if code == statusCode {
				codeMatch = true
				break
			}
		}
		if !codeMatch {
			continue
		}
		keyMatch := len(rule.Keywords) == 0
		for _, kw := range rule.Keywords {
			if strings.Contains(bodyLower, strings.ToLower(kw)) {
				keyMatch = true
				break
			}
		}
		if !keyMatch {
			continue
		}
		return rule.ErrorPassthroughRule
	}
	return nil
}
