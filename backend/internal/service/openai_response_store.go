package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	openAIResponseAccountCachePrefix    = "openai:response:"
	openAIResponseStoreCleanupInterval  = time.Minute
	openAIResponseStoreCleanupMaxPerMap = 512
	openAIResponseStoreMaxEntriesPerMap = 65536
	openAIResponseStoreRedisTimeout     = 3 * time.Second
)

type openAIResponseAccountBinding struct {
	accountID int64
	expiresAt time.Time
}

// HTTP Responses 续链按分组绑定上游账号，保留本地热缓存和跨实例 Redis 绑定。
type openAIResponseStore struct {
	cache GatewayCache

	responseToAccountMu sync.RWMutex
	responseToAccount   map[string]openAIResponseAccountBinding
	lastCleanupUnixNano atomic.Int64
}

func newOpenAIResponseStore(cache GatewayCache) *openAIResponseStore {
	store := &openAIResponseStore{
		cache:             cache,
		responseToAccount: make(map[string]openAIResponseAccountBinding, 256),
	}
	store.lastCleanupUnixNano.Store(time.Now().UnixNano())
	return store
}

func (s *openAIResponseStore) BindResponseAccount(ctx context.Context, groupID int64, responseID string, accountID int64, ttl time.Duration) error {
	id := strings.TrimSpace(responseID)
	if id == "" || accountID <= 0 {
		return nil
	}
	ttl = normalizeOpenAIResponseTTL(ttl)
	s.maybeCleanup()

	expiresAt := time.Now().Add(ttl)
	mapKey := openAIResponseAccountMapKey(groupID, id)
	s.responseToAccountMu.Lock()
	ensureBindingCapacity(s.responseToAccount, mapKey, openAIResponseStoreMaxEntriesPerMap)
	s.responseToAccount[mapKey] = openAIResponseAccountBinding{accountID: accountID, expiresAt: expiresAt}
	s.responseToAccountMu.Unlock()

	if s.cache == nil {
		return nil
	}
	cacheKey := openAIResponseAccountCacheKey(id)
	cacheCtx, cancel := withOpenAIResponseStoreRedisTimeout(ctx)
	defer cancel()
	return s.cache.SetSessionAccountID(cacheCtx, groupID, cacheKey, accountID, ttl)
}

func (s *openAIResponseStore) GetResponseAccount(ctx context.Context, groupID int64, responseID string) (int64, error) {
	id := strings.TrimSpace(responseID)
	if id == "" {
		return 0, nil
	}
	s.maybeCleanup()

	now := time.Now()
	mapKey := openAIResponseAccountMapKey(groupID, id)
	s.responseToAccountMu.RLock()
	if binding, ok := s.responseToAccount[mapKey]; ok {
		if now.Before(binding.expiresAt) {
			accountID := binding.accountID
			s.responseToAccountMu.RUnlock()
			return accountID, nil
		}
	}
	s.responseToAccountMu.RUnlock()

	if s.cache == nil {
		return 0, nil
	}

	cacheKey := openAIResponseAccountCacheKey(id)
	cacheCtx, cancel := withOpenAIResponseStoreRedisTimeout(ctx)
	defer cancel()
	accountID, err := s.cache.GetSessionAccountID(cacheCtx, groupID, cacheKey)
	if err != nil || accountID <= 0 {
		// 缓存读取失败不阻断主流程，按未命中降级。
		return 0, nil
	}
	return accountID, nil
}

func (s *openAIResponseStore) DeleteResponseAccount(ctx context.Context, groupID int64, responseID string) error {
	id := strings.TrimSpace(responseID)
	if id == "" {
		return nil
	}
	s.responseToAccountMu.Lock()
	delete(s.responseToAccount, openAIResponseAccountMapKey(groupID, id))
	s.responseToAccountMu.Unlock()

	if s.cache == nil {
		return nil
	}
	cacheCtx, cancel := withOpenAIResponseStoreRedisTimeout(ctx)
	defer cancel()
	return s.cache.DeleteSessionAccountID(cacheCtx, groupID, openAIResponseAccountCacheKey(id))
}

func (s *openAIResponseStore) maybeCleanup() {
	if s == nil {
		return
	}
	now := time.Now()
	last := time.Unix(0, s.lastCleanupUnixNano.Load())
	if now.Sub(last) < openAIResponseStoreCleanupInterval {
		return
	}
	if !s.lastCleanupUnixNano.CompareAndSwap(last.UnixNano(), now.UnixNano()) {
		return
	}

	// 增量限额清理，避免高规模下一次性全量扫描导致长时间阻塞。
	s.responseToAccountMu.Lock()
	cleanupExpiredAccountBindings(s.responseToAccount, now, openAIResponseStoreCleanupMaxPerMap)
	s.responseToAccountMu.Unlock()

}

func cleanupExpiredAccountBindings(bindings map[string]openAIResponseAccountBinding, now time.Time, maxScan int) {
	if len(bindings) == 0 || maxScan <= 0 {
		return
	}
	scanned := 0
	for key, binding := range bindings {
		if now.After(binding.expiresAt) {
			delete(bindings, key)
		}
		scanned++
		if scanned >= maxScan {
			break
		}
	}
}

func ensureBindingCapacity[T any](bindings map[string]T, incomingKey string, maxEntries int) {
	if len(bindings) < maxEntries || maxEntries <= 0 {
		return
	}
	if _, exists := bindings[incomingKey]; exists {
		return
	}
	// 固定上限保护：淘汰任意一项，优先保证内存有界。
	for key := range bindings {
		delete(bindings, key)
		return
	}
}

func openAIResponseAccountCacheKey(responseID string) string {
	sum := sha256.Sum256([]byte(responseID))
	return openAIResponseAccountCachePrefix + hex.EncodeToString(sum[:])
}

// openAIResponseAccountMapKey 本地热缓存按分组隔离的 key，与 Redis 层保持一致，避免跨组命中。
func openAIResponseAccountMapKey(groupID int64, responseID string) string {
	return fmt.Sprintf("%d:%s", groupID, responseID)
}

func normalizeOpenAIResponseTTL(ttl time.Duration) time.Duration {
	if ttl <= 0 {
		return time.Hour
	}
	return ttl
}

func withOpenAIResponseStoreRedisTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, openAIResponseStoreRedisTimeout)
}

func (s *OpenAIGatewayService) getOpenAIResponseStore() *openAIResponseStore {
	if s == nil {
		return nil
	}
	s.openaiResponseStoreOnce.Do(func() {
		if s.openaiResponseStore == nil {
			s.openaiResponseStore = newOpenAIResponseStore(s.cache)
		}
	})
	return s.openaiResponseStore
}

func (s *OpenAIGatewayService) openAIResponseStickyTTL() time.Duration {
	if s != nil && s.cfg != nil {
		seconds := s.cfg.Gateway.OpenAIScheduler.StickyResponseIDTTLSeconds
		if seconds > 0 {
			return time.Duration(seconds) * time.Second
		}
	}
	return time.Hour
}
