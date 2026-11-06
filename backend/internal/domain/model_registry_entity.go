package domain

// ModelRegistryEntry 是 models 表的一行（后台模型管理页使用）。
type ModelRegistryEntry struct {
	ID               string
	Platform         string
	DisplayName      string
	Family           string
	OwnedBy          string
	ContextWindow    *int
	MaxContextWindow *int
	Media            map[string]bool
	IsReasoning      bool
	Enabled          bool
	Retired          bool
	IsDefaultChat    bool
	IsDefaultTest    bool
	UpstreamID       string
	Version          int64
	Notes            string
	// 读视图：已配价格行数（默认价 + 各组价）
	PriceRowCount int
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
