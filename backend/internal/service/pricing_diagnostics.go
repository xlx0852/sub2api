package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/modelcatalog"
)

// 定价解析诊断。
// 只读：与计费路径共用同一套 Resolve/取价函数，不产生扣费、不改任何状态。
// 回答两个问题：
//  1. 某个 (model, group) 现在每个定价层有没有数据、哪层生效（DescribeResolution）；
//  2. 若今天删除 legacy 层，哪些在售模型会改价 / fail-closed / 缺默认行
//     （DescribeCoverageAudit，Phase 3 数据补齐与 Phase 4 退役的硬闸门）。

// 定价层标识（顺序即解析优先级，见 ModelPricingResolver.Resolve）。
const (
	PricingLayerRegistry   = "registry" // model_prices 注册表（组行 → 默认行）
	PricingLayerPolicy     = "policy"   // 分组售价策略（channel pricing）
	PricingLayerFile       = "file"     // 运行期定价文件
	PricingLayerStatic     = "static"   // 静态常量 / 模型家族兜底
	PricingLayerCatalog    = "catalog"  // 内嵌 catalog fallback_pricing
	PricingLayerFailClosed = "fail_closed"
)

// coverage 审计的状态分类。
const (
	CoverageStatusOK              = "ok"                // 注册表与 legacy 等价
	CoverageStatusRegistryOnly    = "registry_only"     // 仅注册表有价（legacy 未命中，无影响）
	CoverageStatusGroupRowOnly    = "group_row_only"    // 无默认行且 legacy 未命中，但有组行：实际分组计费可解析
	CoverageStatusPolicyPriced    = "policy_priced"     // 无任何注册表价，但售价策略有 per-request/image 计价行（渠道短路计费）
	CoverageStatusMeteredNonToken = "metered_non_token" // 注册表行是 per-request/image/video 且带价：按次计费，不需要 token 价
	CoverageStatusPriceDiffers    = "price_differs"     // 删除 legacy 层会改价
	CoverageStatusWouldFailClosed = "would_fail_closed" // 无默认行但 legacy 有价：删除 legacy 层会 fail-closed
	CoverageStatusUnpriced        = "unpriced"          // 现在就无有效价（无任何行且 legacy 未命中）
)

// PricingLayerReport 单个定价层在诊断时刻的状态。
type PricingLayerReport struct {
	Layer   string `json:"layer"`
	Present bool   `json:"present"`
	Skipped bool   `json:"skipped,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// PricingResolutionReport 一次 (model, group) 的解析层诊断。
type PricingResolutionReport struct {
	Model              string               `json:"model"`
	GroupID            *int64               `json:"group_id,omitempty"`
	WinningSource      string               `json:"winning_source"`
	BillingMode        string               `json:"billing_mode"`
	FailClosed         bool                 `json:"fail_closed"`
	ModelPricingSource string               `json:"model_pricing_source_setting"`
	PipelineMode       string               `json:"pipeline_mode"`
	Layers             []PricingLayerReport `json:"layers"`
}

// PricingPriceSummary 诊断视图里的单价的摘要。
// *_per_mtok 供 UI 展示；*_per_token 是原始值，供种子生成器做逐字节保真的回填。
type PricingPriceSummary struct {
	InputPerMTok  float64 `json:"input_per_mtok,omitempty"`
	OutputPerMTok float64 `json:"output_per_mtok,omitempty"`
	CacheReadMTok float64 `json:"cache_read_per_mtok,omitempty"`
	Currency      string  `json:"currency,omitempty"`

	InputPerToken       float64             `json:"input_per_token,omitempty"`
	OutputPerToken      float64             `json:"output_per_token,omitempty"`
	CacheReadPerToken   float64             `json:"cache_read_per_token,omitempty"`
	CacheWritePerToken  float64             `json:"cache_write_per_token,omitempty"`
	InputPriorityToken  float64             `json:"input_priority_per_token,omitempty"`
	OutputPriorityToken float64             `json:"output_priority_per_token,omitempty"`
	ImageOutputPerToken float64             `json:"image_output_per_token,omitempty"`
	CacheCreation5m     float64             `json:"cache_creation_5m_per_token,omitempty"`
	CacheCreation1h     float64             `json:"cache_creation_1h_per_token,omitempty"`
	LongContext         *PricingLongContext `json:"long_context,omitempty"`
}

// PricingLongContext legacy 解析出的长上下文加价参数（注册表行暂无法表达，
// GPT-5.4 家族由 applyModelSpecificPricingPolicy 在计费侧继续兜底，其余记为退役残余缺口）。
type PricingLongContext struct {
	ThresholdTokens  int     `json:"threshold_tokens"`
	InputMultiplier  float64 `json:"input_multiplier"`
	OutputMultiplier float64 `json:"output_multiplier"`
}

// PricingCoverageEntry coverage 审计里单个模型的判定。
type PricingCoverageEntry struct {
	Model         string               `json:"model"`
	Platform      string               `json:"platform"`
	Status        string               `json:"status"`
	HasDefaultRow bool                 `json:"has_default_row"`
	GroupRows     int                  `json:"group_rows"`
	LegacySource  string               `json:"legacy_source"`
	RegistryPrice *PricingPriceSummary `json:"registry_price,omitempty"`
	LegacyPrice   *PricingPriceSummary `json:"legacy_price,omitempty"`
	Note          string               `json:"note,omitempty"`
}

// PricingCoverageAudit 全量 dry-run 结果：只列问题条目，ok/registry_only 进 summary。
type PricingCoverageAudit struct {
	GeneratedAt time.Time              `json:"generated_at"`
	TotalModels int                    `json:"total_models"`
	Summary     map[string]int         `json:"summary"`
	Entries     []PricingCoverageEntry `json:"entries"`
}

// DescribeResolution 报告某 (model, group) 各定价层的数据与生效层。
// groupID 为 nil 时注册表/售价策略两层标记 skipped（与计费路径一致：无组上下文不查）。
func (r *ModelPricingResolver) DescribeResolution(ctx context.Context, model string, groupID *int64) *PricingResolutionReport {
	if r == nil {
		return nil
	}
	report := &PricingResolutionReport{Model: model, GroupID: groupID}

	if r.billingService != nil {
		// 与计费同源的胜出者：直接复用 Resolve。
		resolved := r.Resolve(ctx, PricingInput{Model: model, GroupID: groupID})
		if resolved != nil {
			report.WinningSource = resolved.Source
			report.BillingMode = string(resolved.Mode)
			report.FailClosed = resolved.Mode == BillingModeToken &&
				resolved.BasePricing == nil && len(resolved.RequestTiers) == 0
		}
		report.PipelineMode = PricingPipelineUnified
	}
	if r.channelService != nil {
		report.ModelPricingSource = r.channelService.modelPricingSource(ctx)
	}

	noGroup := groupID == nil
	report.Layers = append(report.Layers,
		r.registryLayerReport(ctx, model, groupID, noGroup),
		r.policyLayerReport(ctx, model, groupID, noGroup),
		fileLayerReport(r.billingService, model),
		staticLayerReport(r.billingService, model),
		catalogLayerReport(r.billingService, model),
	)
	if report.FailClosed {
		report.Layers = append(report.Layers, PricingLayerReport{Layer: PricingLayerFailClosed, Present: true})
	}
	return report
}

func (r *ModelPricingResolver) registryLayerReport(ctx context.Context, model string, groupID *int64, noGroup bool) PricingLayerReport {
	report := PricingLayerReport{Layer: PricingLayerRegistry}
	if noGroup {
		report.Skipped = true
		report.Detail = "no group context"
		return report
	}
	if r.channelService == nil {
		report.Detail = "channel service unavailable"
		return report
	}
	row := r.channelService.GetModelPrice(ctx, model, groupID)
	if row == nil {
		return report
	}
	report.Present = true
	kind := "default row"
	if row.GroupID != nil {
		kind = fmt.Sprintf("group %d row", *row.GroupID)
	}
	report.Detail = fmt.Sprintf("%s (billing_mode=%s, fx_mode=%s)", kind, row.BillingMode, NormalizePricingFxMode(row.FxMode))
	return report
}

func (r *ModelPricingResolver) policyLayerReport(ctx context.Context, model string, groupID *int64, noGroup bool) PricingLayerReport {
	report := PricingLayerReport{Layer: PricingLayerPolicy}
	if noGroup {
		report.Skipped = true
		report.Detail = "no group context"
		return report
	}
	if r.channelService == nil {
		report.Detail = "channel service unavailable"
		return report
	}
	ch := r.channelService.GetChannelModelPricing(ctx, *groupID, model)
	if ch == nil {
		return report
	}
	mode := ch.BillingMode
	if mode == "" {
		mode = BillingModeToken
	}
	report.Present = true
	detail := fmt.Sprintf("billing_mode=%s, fx_mode=%s", mode, NormalizePricingFxMode(ch.FxMode))
	if mode == BillingModeToken {
		detail += " (legacy token policy retained for compatibility; model_prices wins)"
	}
	report.Detail = detail
	return report
}

func fileLayerReport(billing *BillingService, model string) PricingLayerReport {
	report := PricingLayerReport{Layer: PricingLayerFile}
	if billing == nil || billing.pricingService == nil {
		return report
	}
	key, ok := billing.pricingService.RuntimeDataMatch(model)
	if ok {
		report.Present = true
		report.Detail = key
	}
	return report
}

// staticLayerReport 静态兜底层已随 Phase 4.1 退役，恒不命中；保留条目让前端布局稳定。
func staticLayerReport(*BillingService, string) PricingLayerReport {
	return PricingLayerReport{Layer: PricingLayerStatic, Detail: "retired"}
}

func catalogLayerReport(_ *BillingService, model string) PricingLayerReport {
	report := PricingLayerReport{Layer: PricingLayerCatalog}
	// 内嵌目录 fallback_pricing 已清空（Phase 4.2），此处直查全局目录如实报告。
	if _, ok := modelcatalog.ResolvePriceEntry(strings.ToLower(strings.TrimSpace(model))); ok {
		report.Present = true
	}
	return report
}

// coverageAuditDeps 抽离审计的数据来源，单测可注入缺口模型而不必装配完整服务。
type coverageAuditDeps struct {
	listModels    func(ctx context.Context) ([]domain.ModelRegistryEntry, error)
	defaultRow    func(ctx context.Context, model string) (*domain.ModelPriceRow, error)
	rowToPricing  func(ctx context.Context, row *domain.ModelPriceRow) (*ModelPricing, error)
	legacyPricing func(model string) (*ModelPricing, error)
	legacySource  func(model string) string
	policyPricing func(model string) (string, bool)
}

// DescribeCoverageAudit 对全部登记模型做 legacy 层删除 dry-run（只读）。
// 结果只含问题条目（price_differs / would_fail_closed / unpriced），
// Phase 3 补数与 Phase 4 退役以本清单清零为闸门。
func (r *ModelPricingResolver) DescribeCoverageAudit(ctx context.Context) (*PricingCoverageAudit, error) {
	if r == nil || r.channelService == nil || r.billingService == nil {
		return nil, fmt.Errorf("pricing diagnostics unavailable: resolver not wired")
	}
	deps := coverageAuditDeps{
		listModels: func(ctx context.Context) ([]domain.ModelRegistryEntry, error) {
			return r.channelService.ListModelRegistry(ctx, "", "")
		},
		defaultRow: func(ctx context.Context, model string) (*domain.ModelPriceRow, error) {
			// groupID=nil：仓库语义是只匹配默认行（group_id IS NULL）。
			return r.channelService.GetModelPrice(ctx, model, nil), nil
		},
		rowToPricing:  r.channelService.modelPriceRowToPricing,
		legacyPricing: r.billingService.GetModelPricing,
		// legacySource 语义随退役收口更新：GetModelPricing 现在就是注册表查询，
		// 有价即 "registry"，fail-closed 即 "none"。
		legacySource: func(model string) string {
			if _, err := r.billingService.GetModelPricing(model); err == nil {
				return PricingSourceRegistry
			}
			return "none"
		},
		policyPricing: r.channelService.HasPolicyPerRequestPricing,
	}
	return describeCoverageAudit(ctx, deps)
}

func describeCoverageAudit(ctx context.Context, deps coverageAuditDeps) (*PricingCoverageAudit, error) {
	models, err := deps.listModels(ctx)
	if err != nil {
		return nil, fmt.Errorf("list registry models: %w", err)
	}

	audit := &PricingCoverageAudit{GeneratedAt: time.Now().UTC(), Summary: map[string]int{}}
	for i := range models {
		entry := &models[i]
		if entry.Retired || !entry.Enabled {
			audit.Summary["skipped_retired_or_disabled"]++
			continue
		}
		audit.TotalModels++

		item := PricingCoverageEntry{
			Model:        entry.ID,
			Platform:     entry.Platform,
			GroupRows:    entry.PriceRowCount,
			LegacySource: deps.legacySource(entry.ID),
		}

		var registryPricing *ModelPricing
		row, rowErr := deps.defaultRow(ctx, entry.ID)
		if rowErr != nil {
			item.Note = fmt.Sprintf("registry lookup failed: %v", rowErr)
		} else if row != nil {
			item.HasDefaultRow = true
			if pricing, err := deps.rowToPricing(ctx, row); err != nil {
				item.Note = fmt.Sprintf("registry default row unresolvable: %v", err)
			} else {
				registryPricing = pricing
				item.RegistryPrice = priceSummary(pricing)
			}
		}

		legacy, _ := deps.legacyPricing(entry.ID)
		item.LegacyPrice = priceSummary(legacy)

		switch {
		case registryPricing != nil && legacy != nil:
			if priceTuplesDiffer(legacy, registryPricing) {
				item.Status = CoverageStatusPriceDiffers
			} else {
				item.Status = CoverageStatusOK
			}
		case registryPricing != nil:
			item.Status = CoverageStatusRegistryOnly
		case legacy != nil:
			item.Status = CoverageStatusWouldFailClosed
		case item.GroupRows > 0:
			// legacy 未命中但有组行：model_prices 模式下组内请求经组行解析，
			// 只有新组（无组行）才落 fail-closed —— 不进问题清单，计数留痕。
			item.Status = CoverageStatusGroupRowOnly
		default:
			// 注册表行是 per-request / image / video 模式且带价：这类模型按次或按图计费，
			// 本来就没有 token 价。rowToPricing 对它们返回 nil（缺 token 价），
			// 若不单独识别就会被误报成 unpriced（Grok 的 imagine 系列即是）。
			if mode, ok := nonTokenRegistryPricing(row); ok {
				item.Status = CoverageStatusMeteredNonToken
				item.Note = "billed per-request/image/video via registry row (" + mode + ")"
				break
			}
			// 无任何注册表行且 legacy 未命中：若售价策略有 per-request/image 计价行，
			// 渠道短路计费不依赖默认 token 行，视为已覆盖；否则现在就无价。
			if mode, ok := deps.policyPricing(entry.ID); ok {
				item.Status = CoverageStatusPolicyPriced
				item.Note = "priced via sell-policy " + mode + " row (resolver short-circuit)"
			} else {
				item.Status = CoverageStatusUnpriced
			}
		}
		audit.Summary[item.Status]++
		if item.Status != CoverageStatusOK && item.Status != CoverageStatusRegistryOnly &&
			item.Status != CoverageStatusGroupRowOnly && item.Status != CoverageStatusPolicyPriced &&
			item.Status != CoverageStatusMeteredNonToken {
			audit.Entries = append(audit.Entries, item)
		}
	}
	return audit, nil
}

func priceSummary(p *ModelPricing) *PricingPriceSummary {
	if p == nil {
		return nil
	}
	summary := &PricingPriceSummary{
		InputPerMTok:        p.InputPricePerToken * 1e6,
		OutputPerMTok:       p.OutputPricePerToken * 1e6,
		CacheReadMTok:       p.CacheReadPricePerToken * 1e6,
		Currency:            string(domain.NormalizePricingCurrency(string(p.Currency))),
		InputPerToken:       p.InputPricePerToken,
		OutputPerToken:      p.OutputPricePerToken,
		CacheReadPerToken:   p.CacheReadPricePerToken,
		CacheWritePerToken:  p.CacheCreationPricePerToken,
		InputPriorityToken:  p.InputPricePerTokenPriority,
		OutputPriorityToken: p.OutputPricePerTokenPriority,
		ImageOutputPerToken: p.ImageOutputPricePerToken,
		CacheCreation5m:     p.CacheCreation5mPrice,
		CacheCreation1h:     p.CacheCreation1hPrice,
	}
	if p.LongContextInputThreshold > 0 && (p.LongContextInputMultiplier > 0 || p.LongContextOutputMultiplier > 0) {
		summary.LongContext = &PricingLongContext{
			ThresholdTokens:  p.LongContextInputThreshold,
			InputMultiplier:  p.LongContextInputMultiplier,
			OutputMultiplier: p.LongContextOutputMultiplier,
		}
	}
	return summary
}

// nonTokenRegistryPricing 判断注册表行是否属于「按次/按图/按视频」计费且确实带价。
//
// 这类模型不需要 token 单价：per-request 用 per_request_price，图片用 image_output_price
// 或 image_tiers，视频走分组/策略的 video 档。coverage 审计只看 token 价会把它们误判为
// 「无价」——Grok 的 imagine 系列就是典型。
// isMeteredBillingMode 报告计费模式是否为非 token 计量（per_request / image / video）。
// 渠道策略行（HasPolicyPerRequestPricing）与注册表行（nonTokenRegistryPricing）共用，
// 避免两处各自维护「什么算计量模式」的清单。
func isMeteredBillingMode(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case string(BillingModePerRequest), string(BillingModeImage), string(BillingModeVideo):
		return true
	default:
		return false
	}
}

func nonTokenRegistryPricing(row *domain.ModelPriceRow) (string, bool) {
	if row == nil {
		return "", false
	}
	switch strings.ToLower(strings.TrimSpace(row.BillingMode)) {
	case string(BillingModePerRequest):
		return "per_request", row.PerRequestPrice != nil && *row.PerRequestPrice > 0
	case string(BillingModeImage):
		if row.ImageOutputPrice != nil && *row.ImageOutputPrice > 0 {
			return "image", true
		}
		return "image", len(row.ImageTiers) > 2
	case string(BillingModeVideo):
		// 视频价格在分组配置或策略行里，注册表行只要声明了 video 模式即视为已登记。
		return "video", true
	default:
		return "", false
	}
}
