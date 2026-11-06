package service

import (
	"context"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/antigravity"
	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
)

// 分组可用模型解析：/v1/models 与用户侧「此 Key 可用模型」共用这一份实现。
//
// 存在两份口径时，用户面板显示的模型和客户端实际拿到的模型会漂移——这正是本函数唯一化的
// 目的。任何新增的过滤/覆盖规则都必须加在这里，而不是在某个 handler 里。

// ResolveGroupAvailableModels 返回某分组对客户端暴露的模型清单。
// groupID 为 nil 时按平台聚合全部可调度账号（与 /v1/models 无分组上下文时一致）。
//
// OpenAI 目录默认模型只在「组内存在无 mapping 的账号」时并入：那种账号对全部模型放行，
// 清单必须包含目录。反过来，组内账号全部配了显式 mapping 时清单就只等于映射并集——
// 否则「国模」组会显示 gpt-5.x/6.x 全家桶（运营实测反馈的错数）。
func (s *GatewayService) ResolveGroupAvailableModels(ctx context.Context, groupID *int64, platform string) []string {
	if s == nil {
		return nil
	}
	platform = strings.TrimSpace(platform)
	models, allowAll := s.GetAvailableModelsWithWildcard(ctx, groupID, platform)
	if platform == PlatformOpenAI && allowAll {
		models = MergeModelIDs(openai.DefaultModelIDs(), models)
	}
	return models
}

// ResolveGroupCustomModelsList 在分组配置了自定义清单时按清单过滤，返回最终对外列表。
// enabled=false（未配置或已关闭）时返回 availableModels 原样。
//
// 语义（两条独立原则，不要混）：
//   - 没有自定义清单时，清单 = 账号 mapping 并集。不并入 catalog，避免列出调不通的模型。
//   - 运营显式启用了自定义清单时，其勾选视同人工裁决：清单内的模型只要平台内置支持就放行，
//     即使账号 mapping 里暂时没有（运营可能刚上架、mapping 还没补）。
//
// Anthropic 额外把 antigravity 模型并入候选（沿用旧行为）。
func ResolveGroupCustomModelsList(platform string, availableModels []string, cfg GroupModelsListConfig) ([]string, bool) {
	if !cfg.Enabled || len(cfg.Models) == 0 {
		return availableModels, false
	}
	fallbackModels := DefaultModelIDsForPlatform(platform)
	source := availableModels
	if len(availableModels) > 0 || len(cfg.Models) > 0 {
		// 运营勾选的模型可以来自「账号 mapping 并集」或「平台内置清单」。
		source = MergeModelIDs(availableModels, fallbackModels)
	}
	return filterModelsByCustomList(source, fallbackModels, cfg.Models), true
}

// DefaultModelIDsForPlatform 返回平台内置的默认模型 ID 清单。
// 语义与旧 handler 实现保持一致（Anthropic 合并 antigravity 模型；未知平台退回 claude 默认）。
func DefaultModelIDsForPlatform(platform string) []string {
	switch strings.TrimSpace(platform) {
	case PlatformOpenAI:
		return openai.DefaultModelIDs()
	case PlatformGemini:
		ids := make([]string, 0, len(GeminiDefaultModels()))
		for _, model := range GeminiDefaultModels() {
			ids = append(ids, model.ID)
		}
		return ids
	case PlatformAntigravity:
		models := antigravity.DefaultModels()
		ids := make([]string, 0, len(models))
		for _, model := range models {
			ids = append(ids, model.ID)
		}
		return ids
	case PlatformAnthropic:
		ids := make([]string, 0, len(claude.CurrentDefaultModels())+len(antigravity.DefaultModels()))
		for _, model := range claude.CurrentDefaultModels() {
			ids = append(ids, model.ID)
		}
		for _, model := range antigravity.DefaultModels() {
			ids = append(ids, model.ID)
		}
		return MergeModelIDs(ids, nil)
	case PlatformGrok:
		return xai.DefaultModelIDs()
	case PlatformKimi:
		return KimiDefaultModelIDs()
	default:
		ids := make([]string, 0, len(claude.CurrentDefaultModels()))
		for _, model := range claude.CurrentDefaultModels() {
			ids = append(ids, model.ID)
		}
		return ids
	}
}

// filterModelsByCustomList 按自定义清单过滤：只保留清单中声明且可用模式能够命中的模型。
func filterModelsByCustomList(availableModels, fallbackModels, selectedModels []string) []string {
	if len(selectedModels) == 0 {
		return availableModels
	}
	source := availableModels
	if len(source) == 0 {
		source = fallbackModels
	}
	if len(source) == 0 {
		return nil
	}

	allowed := make([]string, 0, len(source))
	for _, model := range source {
		model = strings.TrimSpace(model)
		if model != "" {
			allowed = append(allowed, model)
		}
	}

	seen := make(map[string]struct{}, len(selectedModels))
	filtered := make([]string, 0, len(selectedModels))
	for _, model := range selectedModels {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		if !customModelsListAllowsModel(allowed, model) {
			continue
		}
		if _, ok := seen[model]; ok {
			continue
		}
		seen[model] = struct{}{}
		filtered = append(filtered, model)
	}
	return filtered
}

// customModelsListAllowsModel 判断模型是否被可用模式命中（支持尾部 * 通配）。
func customModelsListAllowsModel(availablePatterns []string, model string) bool {
	for _, pattern := range availablePatterns {
		if pattern == model {
			return true
		}
		if strings.HasSuffix(pattern, "*") && strings.HasPrefix(model, strings.TrimSuffix(pattern, "*")) {
			return true
		}
	}
	return false
}

// MergeModelIDs 合并两个模型 ID 列表，去重并按输入顺序保留。
func MergeModelIDs(primary, secondary []string) []string {
	seen := make(map[string]struct{}, len(primary)+len(secondary))
	merged := make([]string, 0, len(primary)+len(secondary))
	for _, models := range [][]string{primary, secondary} {
		for _, model := range models {
			model = strings.TrimSpace(model)
			if model == "" {
				continue
			}
			if _, ok := seen[model]; ok {
				continue
			}
			seen[model] = struct{}{}
			merged = append(merged, model)
		}
	}
	return merged
}
