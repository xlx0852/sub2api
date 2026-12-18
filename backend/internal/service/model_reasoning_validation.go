package service

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// ReasoningEffortValidationError 表示客户端显式传入的推理档位不在该模型
// 注册表支持的档位列表中。网关在本地返回 400 并告知正确档位，不转给上游。
type ReasoningEffortValidationError struct {
	Model     string
	Effort    string
	Supported []string
	Default   string
}

func (e *ReasoningEffortValidationError) Error() string {
	if e == nil {
		return "invalid reasoning effort"
	}
	supported := strings.Join(e.Supported, ", ")
	if supported == "" {
		return fmt.Sprintf("model %s does not support reasoning effort %q", e.Model, e.Effort)
	}
	label := "supported reasoning efforts"
	if len(e.Supported) == 1 {
		label = "supported reasoning effort"
	}
	msg := fmt.Sprintf("invalid reasoning effort %q for model %s; %s: %s", e.Effort, e.Model, label, supported)
	if strings.TrimSpace(e.Default) != "" {
		msg += fmt.Sprintf("; default: %s", e.Default)
	}
	return msg
}

// StatusCode 让 handler 侧统一按 400 处理。
func (e *ReasoningEffortValidationError) StatusCode() int { return http.StatusBadRequest }

// validateExplicitReasoningEffort 校验客户端显式传入的推理强度是否属于模型注册表的支持列表。
// 未配置支持档位列表的模型（supported 为空且 default 为空）不做校验，保持原透传行为。
// 接受大小写/连字符变体（x-high / extrahigh 等归一后再比较）；非法值返回
// *ReasoningEffortValidationError，调用方应本地返回 400 并列出正确档位。
func (s *ChannelService) validateExplicitReasoningEffort(ctx context.Context, model, rawEffort string) error {
	effort := strings.TrimSpace(rawEffort)
	if s == nil || effort == "" {
		return nil
	}
	cfg := s.GetModelReasoningConfig(ctx, model)
	if cfg == nil {
		return nil
	}
	supported := cfg.SupportedReasoningLevels
	if len(supported) == 0 {
		// 固定档模型（supported 为空 + default 非空）：只接受该固定档。
		if def := strings.TrimSpace(cfg.DefaultReasoningLevel); def != "" {
			supported = []string{def}
		} else {
			// 未配置档位的模型保持原有透传行为，不做校验。
			return nil
		}
	}
	normalized := normalizeReasoningEffortToken(effort)
	for _, level := range supported {
		if normalized == normalizeReasoningEffortToken(level) {
			return nil
		}
	}
	displaySupported := make([]string, 0, len(supported))
	for _, level := range supported {
		level = strings.TrimSpace(level)
		if level != "" {
			displaySupported = append(displaySupported, level)
		}
	}
	return &ReasoningEffortValidationError{
		Model:     model,
		Effort:    effort,
		Supported: displaySupported,
		Default:   strings.TrimSpace(cfg.DefaultReasoningLevel),
	}
}

// normalizeReasoningEffortToken 归一档位写法：小写、去除分隔符，并把常见别名
// 折叠到注册表标准档位（x-high → xhigh，extrahigh → xhigh，max → max 保留）。
func normalizeReasoningEffortToken(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	v = strings.NewReplacer("-", "", "_", "", " ", "").Replace(v)
	switch v {
	case "extrahigh":
		return "xhigh"
	case "ultra":
		return "ultra"
	}
	return v
}

// normalizeReasoningEffortValue 用于记录/落库与协议字段写入：保留真实档位，
// 只做大小写与常见拼写别名归一，不做跨档位折叠（例如不把 max 改成 xhigh，
// 也不把 minimal/none 丢弃）。未知值保留原样的小写文本，交给模型校验或上游决定。
func normalizeReasoningEffortValue(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return ""
	}
	compact := strings.NewReplacer("-", "", "_", "", " ", "").Replace(v)
	switch compact {
	case "extrahigh":
		return "xhigh"
	case "none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra":
		return compact
	default:
		return v
	}
}

// 各协议显式 effort 提取：只读取客户端请求体里的原始值；不存在返回 ""。
func explicitOpenAIResponsesEffort(body []byte) string {
	root := parseJSONObjectLoose(body)
	if root == nil {
		return ""
	}
	if raw, ok := root["reasoning"]; ok && raw != nil {
		if obj, ok := raw.(map[string]any); ok {
			if effort, exists := obj["effort"]; exists && effort != nil {
				if v, ok := effort.(string); ok {
					return strings.TrimSpace(v)
				}
			}
		}
	}
	if raw, ok := root["reasoning_effort"]; ok && raw != nil {
		if v, ok := raw.(string); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func explicitOpenAIChatEffort(body []byte) string {
	root := parseJSONObjectLoose(body)
	if root == nil {
		return ""
	}
	if raw, ok := root["reasoning_effort"]; ok && raw != nil {
		if v, ok := raw.(string); ok {
			return strings.TrimSpace(v)
		}
	}
	if raw, ok := root["reasoning"]; ok && raw != nil {
		if obj, ok := raw.(map[string]any); ok {
			if effort, exists := obj["effort"]; exists && effort != nil {
				if v, ok := effort.(string); ok {
					return strings.TrimSpace(v)
				}
			}
		}
	}
	return ""
}

func explicitAnthropicEffort(body []byte) string {
	root := parseJSONObjectLoose(body)
	if root == nil {
		return ""
	}
	if raw, ok := root["output_config"]; ok {
		if obj, ok := raw.(map[string]any); ok {
			if effort, exists := obj["effort"]; exists && effort != nil {
				if v, ok := effort.(string); ok {
					return strings.TrimSpace(v)
				}
			}
		}
	}
	return ""
}

func explicitGeminiEffort(body []byte) string {
	root := parseJSONObjectLoose(body)
	if root == nil {
		return ""
	}
	cfg, ok := findGeminiThinkingConfigValue(root)
	if !ok {
		return ""
	}
	for _, key := range []string{"thinkingLevel", "thinking_level"} {
		if raw, exists := cfg[key]; exists && raw != nil {
			if v, ok := raw.(string); ok {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}
