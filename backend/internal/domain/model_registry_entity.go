package domain

import infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"

// ModelRegistryEntry 是 models 表的一行（后台模型管理页使用）。
type ModelRegistryEntry struct {
	ID               string
	Platform         string
	DisplayName      string
	Family           string
	OwnedBy          string
	ContextWindow    *int
	MaxContextWindow *int
	// MaxOutputTokens 是模型单次响应的最大输出 Token；nil 表示未配置。
	MaxOutputTokens *int
	Media           map[string]bool
	// InputTypes 是模型接受的输入类型（text/image/video/pdf）；文本始终允许。
	InputTypes         []string
	SupportsStructured bool
	SupportsWebSearch  bool
	SupportsSystemMsg  bool
	IsReasoning        bool
	// SupportedReasoningLevels 是该模型支持的思考档位（low/medium/high/...）。
	// 空列表 + DefaultReasoningLevel 非空 = 固定档；两者都为空 = 不支持思考/未配置。
	SupportedReasoningLevels []string
	// DefaultReasoningLevel 是默认思考档位；客户端未指定推理强度时网关按它注入。
	DefaultReasoningLevel string
	Enabled               bool
	Retired               bool
	IsDefaultChat         bool
	IsDefaultTest         bool
	UpstreamID            string
	Version               int64
	Notes                 string
	// OfficialPrice 是厂商官方价（模型库维护，售价的基准）。
	OfficialPrice *ModelOfficialPrice
	// 读视图：已配价格行数（默认价 + 各组价）
	PriceRowCount int
}

// ModelOfficialPrice 是模型的厂商官方价。售价行选择 official 模式时按
// 「官方价 × 倍率」派生有效卖价；它不包含分组或上游信息。
type ModelOfficialPrice struct {
	BillingMode         string   `json:"billing_mode,omitempty"`
	Currency            string   `json:"currency,omitempty"`
	InputPrice          *float64 `json:"input_price,omitempty"`
	OutputPrice         *float64 `json:"output_price,omitempty"`
	CacheWritePrice     *float64 `json:"cache_write_price,omitempty"`
	CacheReadPrice      *float64 `json:"cache_read_price,omitempty"`
	InputPricePriority  *float64 `json:"input_price_priority,omitempty"`
	OutputPricePriority *float64 `json:"output_price_priority,omitempty"`
	ImageOutputPrice    *float64 `json:"image_output_price,omitempty"`
	PerRequestPrice     *float64 `json:"per_request_price,omitempty"`
}

// IsEmpty 报告官方价是否未设置任何价格。
func (p *ModelOfficialPrice) IsEmpty() bool {
	if p == nil {
		return true
	}
	return p.InputPrice == nil && p.OutputPrice == nil &&
		p.CacheWritePrice == nil && p.CacheReadPrice == nil &&
		p.InputPricePriority == nil && p.OutputPricePriority == nil &&
		p.ImageOutputPrice == nil && p.PerRequestPrice == nil
}

// ModelReasoningConfig 是模型注册表里的推理档位配置（网关默认档注入读取）。
type ModelReasoningConfig struct {
	ModelID                  string
	SupportedReasoningLevels []string
	DefaultReasoningLevel    string
}

// ModelAliasEntry 是 model_aliases 的一行。
type ModelAliasEntry struct {
	Alias    string
	Platform string
	ModelID  string
	Kind     string
}

// SupplyGapRow 是「有价无供给」审计的一行：模型有启用价格，但没有任何可调度账号映射它。
type SupplyGapRow struct {
	ModelID     string  `json:"model_id"`
	Platform    string  `json:"platform"`
	AliasTarget bool    `json:"alias_target"` // 是否被别名指向（仍可通过别名调用）
	LastUsedAt  *string `json:"last_used_at,omitempty"`
}

// GroupModelPriceStat 是某个分组在 model_prices 中的专属价汇总（分组列表展示用）。
type GroupModelPriceStat struct {
	GroupID           int64
	Count             int
	SampleModels      []string
	ExampleModel      string
	ExampleInput      *float64 // per-token
	ExampleOutput     *float64 // per-token
	ExampleCurrency   string
	ExampleFxMode     string
	ExamplePriceMode  string
	ExampleMultiplier float64
}

// ModelReference 是阻止删除模型的一条引用（账号映射、渠道映射/定价、分组路由、定时诊断）。
type ModelReference struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
}

// ErrModelRegistryNotFound 表示删除的模型不存在。
var ErrModelRegistryNotFound = infraerrors.NotFound("MODEL_NOT_FOUND", "model not found")
