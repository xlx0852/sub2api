package apicompat

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Gemini → OpenAI Chat Completions 响应转换。
//
// 对应 ChatCompletionsToGeminiRequest 的反方向，供 gemini 供给以 OpenAI 协议对外。

// GeminiUsageMetadata 是 Gemini 原生响应里的 usage。
type GeminiUsageMetadata struct {
	PromptTokenCount        int `json:"promptTokenCount"`
	CandidatesTokenCount    int `json:"candidatesTokenCount"`
	CachedContentTokenCount int `json:"cachedContentTokenCount"`
	TotalTokenCount         int `json:"totalTokenCount"`
}

type GeminiCandidate struct {
	Content      GeminiContent `json:"content"`
	FinishReason string        `json:"finishReason"`
	Index        int           `json:"index"`
}

// GeminiResponse 是 generateContent 的响应体。
type GeminiResponse struct {
	Candidates    []GeminiCandidate   `json:"candidates"`
	UsageMetadata GeminiUsageMetadata `json:"usageMetadata"`
	ModelVersion  string              `json:"modelVersion"`
	ResponseID    string              `json:"responseId"`
}

// GeminiToChatCompletionsResponse 把 Gemini 非流式响应转成 OpenAI chat.completion。
func GeminiToChatCompletionsResponse(body []byte, model string) ([]byte, error) {
	var in GeminiResponse
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, fmt.Errorf("decode gemini response: %w", err)
	}

	text, toolCalls := splitGeminiCandidate(in.Candidates)
	finish := ""
	if len(in.Candidates) > 0 {
		finish = mapGeminiFinishReason(in.Candidates[0].FinishReason)
	}

	message := map[string]any{"role": "assistant"}
	if toolCalls != nil {
		message["tool_calls"] = toolCalls
		// 有工具调用时 content 通常为空字符串（与 OpenAI 行为一致）。
		message["content"] = nil
	} else {
		message["content"] = text
	}

	out := map[string]any{
		"id":     firstNonEmptyText(in.ResponseID, "chatcmpl-gemini"),
		"object": "chat.completion",
		"model":  firstNonEmptyText(model, in.ModelVersion),
		"choices": []any{map[string]any{
			"index":         0,
			"message":       message,
			"finish_reason": finish,
		}},
		"usage": map[string]any{
			"prompt_tokens":     in.UsageMetadata.PromptTokenCount,
			"completion_tokens": in.UsageMetadata.CandidatesTokenCount,
			"total_tokens":      in.UsageMetadata.TotalTokenCount,
		},
	}
	return json.Marshal(out)
}

// GeminiToChatCompletionChunk 把 Gemini 流式 chunk 转成 OpenAI delta chunk。
//
// 与 OpenAI 的行为对齐：第一个 chunk 携带 role，最后一帧（带 finishReason）
// 携带 finish_reason 且 delta 为空。
func GeminiToChatCompletionChunk(body []byte, model string, includeRole bool) ([]byte, error) {
	var in GeminiResponse
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, fmt.Errorf("decode gemini stream chunk: %w", err)
	}

	text, toolCalls := splitGeminiCandidate(in.Candidates)
	finish := ""
	if len(in.Candidates) > 0 {
		finish = mapGeminiFinishReason(in.Candidates[0].FinishReason)
	}

	delta := map[string]any{}
	if includeRole {
		delta["role"] = "assistant"
	}
	if text != "" {
		delta["content"] = text
	}
	if toolCalls != nil {
		delta["tool_calls"] = toolCalls
	}

	choice := map[string]any{"index": 0, "delta": delta}
	if finish != "" {
		choice["finish_reason"] = finish
	}

	chunk := map[string]any{
		"id":      firstNonEmptyText(in.ResponseID, "chatcmpl-gemini"),
		"object":  "chat.completion.chunk",
		"model":   firstNonEmptyText(model, in.ModelVersion),
		"choices": []any{choice},
	}
	// usage 只在结束帧带上，避免中途覆盖。
	if finish != "" {
		chunk["usage"] = map[string]any{
			"prompt_tokens":     in.UsageMetadata.PromptTokenCount,
			"completion_tokens": in.UsageMetadata.CandidatesTokenCount,
			"total_tokens":      in.UsageMetadata.TotalTokenCount,
		}
	}
	return json.Marshal(chunk)
}

// splitGeminiCandidate 从候选里分别取出文本与工具调用。
func splitGeminiCandidate(candidates []GeminiCandidate) (string, []any) {
	if len(candidates) == 0 {
		return "", nil
	}
	var text strings.Builder
	var toolCalls []any
	callIndex := 0
	for _, part := range candidates[0].Content.Parts {
		if part.Text != "" {
			text.WriteString(part.Text)
		}
		if part.FunctionCall != nil {
			args, _ := json.Marshal(part.FunctionCall.Args)
			if len(args) == 0 {
				args = []byte("{}")
			}
			toolCalls = append(toolCalls, map[string]any{
				"index": callIndex,
				"id":    fmt.Sprintf("call_%s_%d", part.FunctionCall.Name, callIndex),
				"type":  "function",
				"function": map[string]any{
					"name":      part.FunctionCall.Name,
					"arguments": string(args),
				},
			})
			callIndex++
		}
	}
	return text.String(), toolCalls
}

// mapGeminiFinishReason 把 Gemini 的 finishReason 映射成 OpenAI 的 finish_reason。
func mapGeminiFinishReason(reason string) string {
	switch strings.ToUpper(strings.TrimSpace(reason)) {
	case "STOP":
		return "stop"
	case "MAX_TOKENS":
		return "length"
	case "SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII":
		return "content_filter"
	case "":
		return ""
	default:
		return "stop"
	}
}

func firstNonEmptyText(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
