package admin

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

// 模型注册表后台接口（model-registry 能力）。
// 价格写入的三条护栏在 service 层：未登记模型禁止配价、空价行拒绝、别名冲突拒绝。

type modelRegistryResponse struct {
	ID                       string                     `json:"id"`
	Platform                 string                     `json:"platform"`
	DisplayName              string                     `json:"display_name"`
	Family                   string                     `json:"family"`
	OwnedBy                  string                     `json:"owned_by"`
	ContextWindow            *int                       `json:"context_window"`
	MaxContextWindow         *int                       `json:"max_context_window"`
	MaxOutputTokens          *int                       `json:"max_output_tokens"`
	Media                    map[string]bool            `json:"media"`
	InputTypes               []string                   `json:"input_types"`
	SupportsStructured       bool                       `json:"supports_structured_outputs"`
	SupportsWebSearch        bool                       `json:"supports_web_search"`
	SupportsSystemMessages   bool                       `json:"supports_system_messages"`
	IsReasoning              bool                       `json:"is_reasoning"`
	SupportedReasoningLevels []string                   `json:"supported_reasoning_levels"`
	DefaultReasoningLevel    string                     `json:"default_reasoning_level"`
	Enabled                  bool                       `json:"enabled"`
	Retired                  bool                       `json:"retired"`
	IsDefaultChat            bool                       `json:"is_default_chat"`
	IsDefaultTest            bool                       `json:"is_default_test"`
	UpstreamID               string                     `json:"upstream_id"`
	Version                  int64                      `json:"version"`
	Notes                    string                     `json:"notes"`
	OfficialPrice            *domain.ModelOfficialPrice `json:"official_price"`
	PriceRowCount            int                        `json:"price_row_count"`
}

// ListModels 返回模型清单。
// GET /api/v1/admin/models?platform=&search=
func (h *ChannelHandler) ListModels(c *gin.Context) {
	models, err := h.channelService.ListModelRegistry(c.Request.Context(),
		c.Query("platform"), c.Query("search"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]modelRegistryResponse, 0, len(models))
	for _, m := range models {
		out = append(out, modelRegistryResponse{
			ID: m.ID, Platform: m.Platform, DisplayName: m.DisplayName, Family: m.Family,
			OwnedBy: m.OwnedBy, ContextWindow: m.ContextWindow, MaxContextWindow: m.ContextWindow,
			MaxOutputTokens: m.MaxOutputTokens, Media: m.Media, InputTypes: m.InputTypes,
			SupportsStructured: m.SupportsStructured, SupportsWebSearch: m.SupportsWebSearch,
			SupportsSystemMessages: m.SupportsSystemMsg, IsReasoning: m.IsReasoning,
			SupportedReasoningLevels: m.SupportedReasoningLevels,
			DefaultReasoningLevel:    m.DefaultReasoningLevel,
			Enabled:                  m.Enabled, Retired: m.Retired,
			IsDefaultChat: m.IsDefaultChat, IsDefaultTest: m.IsDefaultTest,
			UpstreamID: m.UpstreamID, Version: m.Version, Notes: m.Notes,
			OfficialPrice: m.OfficialPrice,
			PriceRowCount: m.PriceRowCount,
		})
	}
	response.Success(c, gin.H{"items": out})
}

type upsertModelRequest struct {
	ID                       string                     `json:"id" binding:"required,max=200"`
	Platform                 string                     `json:"platform" binding:"required,max=32"`
	DisplayName              string                     `json:"display_name"`
	Family                   string                     `json:"family"`
	OwnedBy                  string                     `json:"owned_by"`
	ContextWindow            *int                       `json:"context_window"`
	MaxContextWindow         *int                       `json:"max_context_window"`
	MaxOutputTokens          *int                       `json:"max_output_tokens"`
	Media                    map[string]bool            `json:"media"`
	InputTypes               []string                   `json:"input_types"`
	SupportsStructured       bool                       `json:"supports_structured_outputs"`
	SupportsWebSearch        bool                       `json:"supports_web_search"`
	SupportsSystemMessages   *bool                      `json:"supports_system_messages"`
	IsReasoning              bool                       `json:"is_reasoning"`
	SupportedReasoningLevels []string                   `json:"supported_reasoning_levels"`
	DefaultReasoningLevel    string                     `json:"default_reasoning_level"`
	Enabled                  *bool                      `json:"enabled"`
	Retired                  bool                       `json:"retired"`
	IsDefaultChat            bool                       `json:"is_default_chat"`
	IsDefaultTest            bool                       `json:"is_default_test"`
	UpstreamID               string                     `json:"upstream_id"`
	Notes                    string                     `json:"notes"`
	Version                  int64                      `json:"version"`
	OfficialPrice            *domain.ModelOfficialPrice `json:"official_price"`
}

// effectiveContextWindow 合并旧 max_context_window：数据库只保留 context_window，
// 旧客户端若传了更大的 max_context_window，则以较大者为准落库。
func effectiveContextWindow(ctxWin, maxCtx *int) *int {
	if maxCtx == nil {
		return ctxWin
	}
	if ctxWin == nil || *maxCtx > *ctxWin {
		return maxCtx
	}
	return ctxWin
}

// UpsertModel 新增/更新模型。
// PUT /api/v1/admin/models
func (h *ChannelHandler) UpsertModel(c *gin.Context) {
	var req upsertModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorFrom(c, infraerrors.BadRequest("INVALID_MODEL", err.Error()))
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	supportsSystemMessages := true
	if req.SupportsSystemMessages != nil {
		supportsSystemMessages = *req.SupportsSystemMessages
	}
	entry := &domain.ModelRegistryEntry{
		ID: req.ID, Platform: req.Platform, DisplayName: req.DisplayName, Family: req.Family,
		OwnedBy: req.OwnedBy, ContextWindow: effectiveContextWindow(req.ContextWindow, req.MaxContextWindow),
		MaxOutputTokens: req.MaxOutputTokens, Media: req.Media, InputTypes: req.InputTypes,
		SupportsStructured: req.SupportsStructured, SupportsWebSearch: req.SupportsWebSearch,
		SupportsSystemMsg: supportsSystemMessages, IsReasoning: req.IsReasoning,
		SupportedReasoningLevels: req.SupportedReasoningLevels,
		DefaultReasoningLevel:    req.DefaultReasoningLevel,
		Enabled:                  enabled, Retired: req.Retired,
		IsDefaultChat: req.IsDefaultChat, IsDefaultTest: req.IsDefaultTest,
		UpstreamID: req.UpstreamID, Notes: req.Notes,
		OfficialPrice: req.OfficialPrice,
	}
	if err := h.channelService.UpsertModelRegistry(c.Request.Context(), entry, req.Version); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"id": entry.ID})
}

type modelAliasRequest struct {
	Aliases []struct {
		Alias    string `json:"alias" binding:"required,max=200"`
		Platform string `json:"platform" binding:"max=32"`
		Kind     string `json:"kind" binding:"omitempty,oneof=alias id_override id_reverse retired"`
	} `json:"aliases"`
}

// ListModelAliases 返回某模型的别名。
// GET /api/v1/admin/models/:id/aliases
func (h *ChannelHandler) ListModelAliases(c *gin.Context) {
	aliases, err := h.channelService.ListModelAliasesFor(c.Request.Context(), c.Param("id"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": aliases})
}

// ReplaceModelAliases 覆盖某模型的别名集合。
// PUT /api/v1/admin/models/:id/aliases
func (h *ChannelHandler) ReplaceModelAliases(c *gin.Context) {
	var req modelAliasRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorFrom(c, infraerrors.BadRequest("INVALID_ALIAS", err.Error()))
		return
	}
	modelID := c.Param("id")
	aliases := make([]domain.ModelAliasEntry, 0, len(req.Aliases))
	for _, a := range req.Aliases {
		aliases = append(aliases, domain.ModelAliasEntry{
			Alias: a.Alias, Platform: a.Platform, ModelID: modelID, Kind: a.Kind,
		})
	}
	if err := h.channelService.ReplaceModelAliases(c.Request.Context(), modelID, aliases); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"id": modelID})
}

type upsertModelPriceRequest struct {
	// GroupID 为空表示"平台默认价"（兜底）。
	GroupID     *int64   `json:"group_id"`
	BillingMode string   `json:"billing_mode" binding:"omitempty,oneof=token per_request image"`
	Currency    string   `json:"currency" binding:"omitempty,oneof=USD CNY"`
	FxMode      string   `json:"fx_mode" binding:"omitempty,oneof=manual cny_native"`
	CostID      *int64   `json:"cost_id"`
	FxRate      *float64 `json:"fx_rate"`
	MarkupPct   float64  `json:"markup_pct"`

	InputPrice          *float64 `json:"input_price"`
	OutputPrice         *float64 `json:"output_price"`
	CacheWritePrice     *float64 `json:"cache_write_price"`
	CacheReadPrice      *float64 `json:"cache_read_price"`
	InputPricePriority  *float64 `json:"input_price_priority"`
	OutputPricePriority *float64 `json:"output_price_priority"`
	ImageOutputPrice    *float64 `json:"image_output_price"`
	PerRequestPrice     *float64 `json:"per_request_price"`
	// ContextTiers 显式长上下文分档；省略=保留已有分档，[]=清空分档。
	ContextTiers *json.RawMessage `json:"context_tiers"`
	// ImageTiers 图片/按次标签分层价；省略=保留已有分档，[]=清空分档。
	ImageTiers *json.RawMessage `json:"image_tiers"`
	// PriceMode 卖价来源：official（官方价 × 倍率）或 manual（手动固定价）。
	PriceMode       string  `json:"price_mode" binding:"omitempty,oneof=official manual"`
	PriceMultiplier float64 `json:"price_multiplier"`
}

// UpsertModelPrice 写入某模型的一条价格行。
// PUT /api/v1/admin/models/:id/price
func (h *ChannelHandler) UpsertModelPrice(c *gin.Context) {
	var req upsertModelPriceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorFrom(c, infraerrors.BadRequest("INVALID_MODEL_PRICE", err.Error()))
		return
	}
	row := &domain.ModelPriceRow{
		ModelID:             strings.TrimSpace(c.Param("id")),
		GroupID:             req.GroupID,
		BillingMode:         req.BillingMode,
		Currency:            req.Currency,
		FxMode:              req.FxMode,
		CostID:              req.CostID,
		FxRate:              req.FxRate,
		MarkupPct:           req.MarkupPct,
		InputPrice:          req.InputPrice,
		OutputPrice:         req.OutputPrice,
		CacheWritePrice:     req.CacheWritePrice,
		CacheReadPrice:      req.CacheReadPrice,
		InputPricePriority:  req.InputPricePriority,
		OutputPricePriority: req.OutputPricePriority,
		ImageOutputPrice:    req.ImageOutputPrice,
		PerRequestPrice:     req.PerRequestPrice,
		Enabled:             true,
		PriceMode:           req.PriceMode,
		PriceMultiplier:     req.PriceMultiplier,
	}
	if req.ContextTiers != nil {
		row.ContextTiers = []byte(*req.ContextTiers)
	}
	if req.ImageTiers != nil {
		row.ImageTiers = []byte(*req.ImageTiers)
	}
	if err := h.channelService.UpsertModelPrice(c.Request.Context(), row); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"model_id": row.ModelID})
}

// DeleteModelPrice 删除某模型的一条价格行（?group_id= 为空表示默认价）。
// DELETE /api/v1/admin/models/:id/price
func (h *ChannelHandler) DeleteModelPrice(c *gin.Context) {
	var groupID *int64
	if raw := strings.TrimSpace(c.Query("group_id")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v <= 0 {
			response.ErrorFrom(c, infraerrors.BadRequest("INVALID_GROUP_ID", "invalid group_id"))
			return
		}
		groupID = &v
	}
	if err := h.channelService.DeleteModelPrice(c.Request.Context(), c.Param("id"), groupID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"model_id": c.Param("id")})
}

// DeleteModel 删除模型条目（存在引用时返回 409 并列出引用）。
// DELETE /api/v1/admin/models/:id
func (h *ChannelHandler) DeleteModel(c *gin.Context) {
	modelID := strings.TrimSpace(c.Param("id"))
	if modelID == "" {
		response.ErrorFrom(c, infraerrors.BadRequest("MODEL_REQUIRED", "model id is required"))
		return
	}
	if err := h.channelService.DeleteModelRegistry(c.Request.Context(), modelID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"model_id": modelID})
}

// modelPriceRowResponse 是价格行的后台视图（价格单位：每 token，前端乘 1e6 显示）。
type modelPriceRowResponse struct {
	ID                  int64    `json:"id"`
	ModelID             string   `json:"model_id"`
	GroupID             *int64   `json:"group_id"`
	BillingMode         string   `json:"billing_mode"`
	Currency            string   `json:"currency"`
	FxMode              string   `json:"fx_mode"`
	CostID              *int64   `json:"cost_id"`
	FxRate              *float64 `json:"fx_rate"`
	MarkupPct           float64  `json:"markup_pct"`
	InputPrice          *float64 `json:"input_price"`
	OutputPrice         *float64 `json:"output_price"`
	CacheWritePrice     *float64 `json:"cache_write_price"`
	CacheReadPrice      *float64 `json:"cache_read_price"`
	InputPricePriority  *float64 `json:"input_price_priority"`
	OutputPricePriority *float64 `json:"output_price_priority"`
	ImageOutputPrice    *float64 `json:"image_output_price"`
	PerRequestPrice     *float64 `json:"per_request_price"`
	// ContextTiers 是 model_prices.context_tiers 显式长上下文分档配置（原样 JSON）。
	ContextTiers json.RawMessage `json:"context_tiers,omitempty"`
	// ImageTiers 是 model_prices.image_tiers 图片/按次分层价（原样 JSON）。
	ImageTiers      json.RawMessage `json:"image_tiers,omitempty"`
	PriceMode       string          `json:"price_mode"`
	PriceMultiplier float64         `json:"price_multiplier"`
	Enabled         bool            `json:"enabled"`
	Version         int64           `json:"version"`
}

// ListModelPrices 返回某模型的全部价格行。
// GET /api/v1/admin/models/:id/prices
func (h *ChannelHandler) ListModelPrices(c *gin.Context) {
	rows, err := h.channelService.ListModelPricesFor(c.Request.Context(), c.Param("id"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]modelPriceRowResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, modelPriceRowToResponse(&r))
	}
	response.Success(c, gin.H{"items": out})
}

func modelPriceRowToResponse(r *domain.ModelPriceRow) modelPriceRowResponse {
	return modelPriceRowResponse{
		ID: r.ID, ModelID: r.ModelID, GroupID: r.GroupID, BillingMode: r.BillingMode,
		Currency: r.Currency, FxMode: r.FxMode, CostID: r.CostID, FxRate: r.FxRate,
		MarkupPct: r.MarkupPct, InputPrice: r.InputPrice, OutputPrice: r.OutputPrice,
		CacheWritePrice: r.CacheWritePrice, CacheReadPrice: r.CacheReadPrice,
		InputPricePriority: r.InputPricePriority, OutputPricePriority: r.OutputPricePriority,
		ImageOutputPrice: r.ImageOutputPrice, PerRequestPrice: r.PerRequestPrice,
		ContextTiers: nonEmptyContextTiers(r.ContextTiers),
		ImageTiers:   nonEmptyContextTiers(r.ImageTiers),
		PriceMode:    r.PriceMode, PriceMultiplier: r.PriceMultiplier,
		Enabled: r.Enabled, Version: r.Version,
	}
}

// modelPriceListRowResponse 是全量价目列表的一行（带模型/分组元信息）。
type modelPriceListRowResponse struct {
	modelPriceRowResponse
	GroupName          string                     `json:"group_name"`
	ModelPlatform      string                     `json:"model_platform"`
	ModelDisplay       string                     `json:"model_display"`
	ModelFamily        string                     `json:"model_family"`
	ModelEnabled       bool                       `json:"model_enabled"`
	ModelRetired       bool                       `json:"model_retired"`
	ModelContextWin    *int                       `json:"model_context_window"`
	ModelOfficialPrice *domain.ModelOfficialPrice `json:"model_official_price"`
}

// ListAllModelPrices 返回全量价格行（后台价目总览/搜索）。
// GET /api/v1/admin/model-prices?search=
func (h *ChannelHandler) ListAllModelPrices(c *gin.Context) {
	var groupID *int64
	if raw := strings.TrimSpace(c.Query("group_id")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v <= 0 {
			response.ErrorFrom(c, infraerrors.BadRequest("INVALID_GROUP_ID", "invalid group_id"))
			return
		}
		groupID = &v
	}
	items, err := h.channelService.ListAllModelPrices(c.Request.Context(), c.Query("search"), groupID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]modelPriceListRowResponse, 0, len(items))
	for i := range items {
		it := &items[i]
		out = append(out, modelPriceListRowResponse{
			modelPriceRowResponse: modelPriceRowToResponse(&it.ModelPriceRow),
			GroupName:             it.GroupName,
			ModelPlatform:         it.ModelPlatform,
			ModelDisplay:          it.ModelDisplay,
			ModelFamily:           it.ModelFamily,
			ModelEnabled:          it.ModelEnabled,
			ModelRetired:          it.ModelRetired,
			ModelContextWin:       it.ModelContextWin,
			ModelOfficialPrice:    it.ModelOfficialPrice,
		})
	}
	response.Success(c, gin.H{"items": out})
}

// nonEmptyContextTiers 仅在非空数组时返回分档配置，空数组按未配置省略。
func nonEmptyContextTiers(raw []byte) json.RawMessage {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "[]" {
		return nil
	}
	return json.RawMessage(raw)
}

// DescribeSupplyGaps 列出「有价无供给」的模型（只读诊断）。
// GET /api/v1/admin/models/supply-gaps
func (h *ChannelHandler) DescribeSupplyGaps(c *gin.Context) {
	gaps, err := h.channelService.DescribeSupplyGaps(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gaps)
}
