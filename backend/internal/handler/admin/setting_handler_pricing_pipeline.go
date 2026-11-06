package admin

import (
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// PricingPipelineSettings 是定价相关的后台视图。
//
// 管线模式与价格来源已随双跑收口退役（openspec: retire-legacy-pricing-layers 5.1）：
// 两者现在恒为 unified / model_prices，不再作为可切换项暴露。仍保留字段是为了让前端
// 与旧客户端能读到当前值（只读），而不是报错。
//
// 唯一还可切换的是 RegistrySource —— 它控制启动期从哪装载模型注册表，语义与运行时
// 定价路径不同。
type PricingPipelineSettings struct {
	// Mode 恒为 unified（只读，保留字段兼容）。
	Mode string `json:"mode"`
	// Configured 恒为 unified。
	Configured string `json:"configured"`
	// Modes 只剩 unified。
	Modes []string `json:"modes"`
	// PricingSource 恒为 model_prices（只读，保留字段兼容）。
	PricingSource string `json:"pricing_source"`
	// PricingSources 只剩 model_prices。
	PricingSources []string `json:"pricing_sources"`
	// RegistrySource 是模型注册表来源：file（编译进二进制的 catalog）/ db。
	RegistrySource  string   `json:"registry_source"`
	RegistrySources []string `json:"registry_sources"`
}

// GetPricingPipelineSettings 读取定价设置。
// GET /api/v1/admin/settings/pricing-pipeline
func (h *SettingHandler) GetPricingPipelineSettings(c *gin.Context) {
	ctx := c.Request.Context()
	registrySource, err := h.settingService.GetRawValue(ctx, service.SettingKeyModelRegistrySource)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, PricingPipelineSettings{
		Mode:            service.PricingPipelineUnified,
		Configured:      service.PricingPipelineUnified,
		Modes:           []string{service.PricingPipelineUnified},
		PricingSource:   service.PricingModelSourceRegistry,
		PricingSources:  []string{service.PricingModelSourceRegistry},
		RegistrySource:  service.NormalizeModelRegistrySourceForAPI(registrySource),
		RegistrySources: []string{service.ModelRegistrySourceFile, service.ModelRegistrySourceDB},
	})
}

// updatePricingPipelineSettingsRequest 更新定价设置请求。
type updatePricingPipelineSettingsRequest struct {
	// 管线模式与价格来源已退役，传了会被拒绝。
	Mode           string `json:"mode"`
	PricingSource  string `json:"pricing_source"`
	RegistrySource string `json:"registry_source" binding:"omitempty,oneof=file db"`
}

// UpdatePricingPipelineSettings 更新定价设置。
//
// 唯一可写的是 registry_source（且 dual 已退役，只接受 file / db）。
// mode 与 pricing_source 保留字段仅为给出明确错误，而不是静默忽略。
// PUT /api/v1/admin/settings/pricing-pipeline
func (h *SettingHandler) UpdatePricingPipelineSettings(c *gin.Context) {
	var req updatePricingPipelineSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorFrom(c, infraerrors.BadRequest("INVALID_PRICING_SETTINGS",
			"registry_source must be one of file, db"))
		return
	}
	if strings.TrimSpace(req.Mode) != "" {
		response.ErrorFrom(c, infraerrors.BadRequest("PRICING_PIPELINE_RETIRED",
			"pricing pipeline mode is fixed to unified; the legacy/shadow switches were retired"))
		return
	}
	if strings.TrimSpace(req.PricingSource) != "" {
		response.ErrorFrom(c, infraerrors.BadRequest("PRICING_SOURCE_RETIRED",
			"pricing source is fixed to model_prices; the legacy/dual switches were retired"))
		return
	}
	if strings.TrimSpace(req.RegistrySource) == "" {
		response.ErrorFrom(c, infraerrors.BadRequest("EMPTY_SETTINGS",
			"provide registry_source"))
		return
	}
	ctx := c.Request.Context()
	src := service.NormalizeModelRegistrySourceForAPI(req.RegistrySource)
	if err := h.settingService.SetRawValue(ctx, service.SettingKeyModelRegistrySource, src); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.GetPricingPipelineSettings(c)
}
