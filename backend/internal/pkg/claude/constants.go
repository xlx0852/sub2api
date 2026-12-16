// Package claude provides constants and helpers for Claude API integration.
package claude

// Beta header 常量（Anthropic 协议能力标识）

const (
	BetaOAuth                    = "oauth-2025-04-20"
	BetaInterleavedThinking      = "interleaved-thinking-2025-05-14"
	BetaTokenCounting            = "token-counting-2024-11-01"
	BetaFastMode                 = "fast-mode-2026-02-01"

	BetaContextManagement = "context-management-2025-06-27"
)

// DroppedBetas 是转发时需要从 anthropic-beta header 中移除的 beta token 列表。
// 这些 token 是客户端特有的，不应透传给上游 API。
var DroppedBetas = []string{}

// DefaultCacheControlTTL 是网关代理为自己生成的 cache_control 块默认使用的 ttl。
const DefaultCacheControlTTL = "5m"

// Model 表示一个 Claude 模型
type Model struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	DisplayName string `json:"display_name"`
	CreatedAt   string `json:"created_at"`
}

// DefaultModels Claude Code 客户端支持的默认模型列表（由 modelcatalog 填充）。
var DefaultModels []Model

// DefaultModelIDs 返回默认模型的 ID 列表
func DefaultModelIDs() []string {
	models := CurrentDefaultModels()
	ids := make([]string, len(models))
	for i, m := range models {
		ids[i] = m.ID
	}
	return ids
}

// DefaultTestModel 测试时使用的默认模型（由 modelcatalog 填充）。
var DefaultTestModel = "claude-sonnet-4-5-20250929"

// ModelIDOverrides Claude OAuth 请求需要的模型 ID 映射（由 modelcatalog 填充）。
var ModelIDOverrides map[string]string

// ModelIDReverseOverrides 用于将上游模型 ID 还原为短名（由 modelcatalog 填充）。
var ModelIDReverseOverrides map[string]string

// NormalizeModelID 根据 Claude OAuth 规则映射模型
func NormalizeModelID(id string) string {
	if id == "" {
		return id
	}
	if mapped, ok := CurrentModelIDOverrides()[id]; ok {
		return mapped
	}
	return id
}
