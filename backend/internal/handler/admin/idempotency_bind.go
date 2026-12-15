package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *AccountHandler) SetIdempotencyCoordinator(c *service.IdempotencyCoordinator) {
	if h != nil {
		h.idempotency = c
	}
}

func (h *UserHandler) SetIdempotencyCoordinator(c *service.IdempotencyCoordinator) {
	if h != nil {
		h.idempotency = c
	}
}

func (h *ProxyHandler) SetIdempotencyCoordinator(c *service.IdempotencyCoordinator) {
	if h != nil {
		h.idempotency = c
	}
}

func (h *RedeemHandler) SetIdempotencyCoordinator(c *service.IdempotencyCoordinator) {
	if h != nil {
		h.idempotency = c
	}
}

func (h *UsageHandler) SetIdempotencyCoordinator(c *service.IdempotencyCoordinator) {
	if h != nil {
		h.idempotency = c
	}
}

// getAdminIDFromContext returns the authenticated admin user ID, or 0 when absent.
func getAdminIDFromContext(c *gin.Context) int64 {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		return 0
	}
	return subject.UserID
}
