package admin

import (
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

// L3 修饰因子（price_modifiers）的后台接口。
// 修饰因子只在统一管线里生效，同一 scope 内首个命中生效。

type priceModifierResponse struct {
	ID          int64   `json:"id"`
	Scope       string  `json:"scope"`
	Target      string  `json:"target"`
	Kind        string  `json:"kind"`
	WhenMode    string  `json:"when_mode"`
	WindowStart string  `json:"window_start"`
	WindowEnd   string  `json:"window_end"`
	TZ          string  `json:"tz"`
	Weekdays    []int   `json:"weekdays"`
	TierValue   string  `json:"tier_value"`
	Multiplier  float64 `json:"multiplier"`
	Enabled     bool    `json:"enabled"`
	Priority    int     `json:"priority"`
	Notes       string  `json:"notes"`
}

func priceModifierToResponse(m *domain.PriceModifier) priceModifierResponse {
	weekdays := m.Weekdays
	if weekdays == nil {
		weekdays = []int{}
	}
	return priceModifierResponse{
		ID: m.ID, Scope: string(m.Scope), Target: m.Target, Kind: m.Kind,
		WhenMode: m.WhenMode, WindowStart: m.WindowStart, WindowEnd: m.WindowEnd,
		TZ: m.TZ, Weekdays: weekdays, TierValue: m.TierValue, Multiplier: m.Multiplier,
		Enabled: m.Enabled, Priority: m.Priority, Notes: m.Notes,
	}
}

// ListPriceModifiers 返回全部修饰因子（含禁用）。
// GET /api/v1/admin/settings/price-modifiers
func (h *ChannelHandler) ListPriceModifiers(c *gin.Context) {
	mods, err := h.channelService.ListAllPriceModifiers(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]priceModifierResponse, 0, len(mods))
	for i := range mods {
		out = append(out, priceModifierToResponse(&mods[i]))
	}
	response.Success(c, gin.H{"items": out})
}

type upsertPriceModifierRequest struct {
	// ID > 0 表示更新已有行；0 表示新增。
	ID          int64    `json:"id"`
	Scope       string   `json:"scope" binding:"required,oneof=vendor_time request_tier group_time"`
	Target      string   `json:"target" binding:"max=200"`
	Kind        string   `json:"kind" binding:"omitempty,oneof=window tier"`
	WhenMode    string   `json:"when_mode" binding:"omitempty,oneof=inside outside"`
	WindowStart string   `json:"window_start" binding:"max=5"`
	WindowEnd   string   `json:"window_end" binding:"max=5"`
	TZ          string   `json:"tz" binding:"max=64"`
	Weekdays    []int    `json:"weekdays"`
	TierValue   string   `json:"tier_value" binding:"max=32"`
	Multiplier  *float64 `json:"multiplier" binding:"required"`
	Enabled     *bool    `json:"enabled"`
	Priority    int      `json:"priority"`
	Notes       string   `json:"notes" binding:"max=500"`
}

// UpsertPriceModifier 新增或更新一条修饰因子。
// POST /api/v1/admin/settings/price-modifiers
func (h *ChannelHandler) UpsertPriceModifier(c *gin.Context) {
	var req upsertPriceModifierRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorFrom(c, infraerrors.BadRequest("INVALID_PRICE_MODIFIER", err.Error()))
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	mod := &domain.PriceModifier{
		ID:          req.ID,
		Scope:       domain.PriceModifierScope(req.Scope),
		Target:      req.Target,
		Kind:        req.Kind,
		WhenMode:    req.WhenMode,
		WindowStart: req.WindowStart,
		WindowEnd:   req.WindowEnd,
		TZ:          req.TZ,
		Weekdays:    req.Weekdays,
		TierValue:   req.TierValue,
		Multiplier:  *req.Multiplier,
		Enabled:     enabled,
		Priority:    req.Priority,
		Notes:       req.Notes,
	}
	saved, err := h.channelService.UpsertPriceModifier(c.Request.Context(), mod)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, priceModifierToResponse(saved))
}

// DeletePriceModifier 删除一条修饰因子。
// DELETE /api/v1/admin/settings/price-modifiers/:id
func (h *ChannelHandler) DeletePriceModifier(c *gin.Context) {
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		response.ErrorFrom(c, infraerrors.BadRequest("INVALID_PRICE_MODIFIER_ID", "invalid id"))
		return
	}
	if err := h.channelService.DeletePriceModifier(c.Request.Context(), id); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"id": id})
}
