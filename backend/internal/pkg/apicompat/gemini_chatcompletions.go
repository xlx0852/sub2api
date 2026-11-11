package apicompat

import (
	"encoding/json"
	"fmt"
	"strings"
)

// OpenAI Chat Completions ⇄ Gemini 原生协议转换。
//
// 为什么需要：ZCode（以及多数 OpenAI 兼容客户端）只会说 chat/completions，
// 而 gemini 供给只提供原生 /v1beta/models/{model}:generateContent。
// 这两套协议在结构上没有对应关系（messages 数组 vs contents+parts；
// choices[].delta vs candidates[].content.parts），因此需要一层显式转换，
// 而不是简单地改 URL 透传。
//
// 转换原则：
//   - role 映射：system/developer → systemInstruction；user → user；
//     assistant → model；tool → functionResponse
//   - 文本：content(string) → parts[{text}]
//   - 工具调用：assistant.tool_calls → parts[{functionCall}]；
//     role=tool 的消息 → parts[{functionResponse}]
//   - 采样参数：temperature / top_p / max_tokens → generationConfig
//   - 返回方向：candidates → choices，finishReason → finish_reason

// GeminiPart 是 Gemini 原生 parts 数组里的一个元素。
type GeminiPart struct {
	Text             string                  `json:"text,omitempty"`
	FunctionCall     *GeminiFunctionCall     `json:"functionCall,omitempty"`
	FunctionResponse *GeminiFunctionResponse `json:"functionResponse,omitempty"`
	// InlineData 用于图片等二进制输入。
	InlineData *GeminiInlineData `json:"inlineData,omitempty"`
}

type GeminiFunctionCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args,omitempty"`
}

type GeminiFunctionResponse struct {
	Name     string         `json:"name"`
	Response map[string]any `json:"response,omitempty"`
}

type GeminiInlineData struct {
	MIMEType string `json:"mimeType"`
	Data     string `json:"data"`
}

// GeminiContent 是 Gemini 原生 contents 数组里的一个元素。
type GeminiContent struct {
	Role  string       `json:"role"`
	Parts []GeminiPart `json:"parts"`
}

type GeminiGenerationConfig struct {
	Temperature     *float64 `json:"temperature,omitempty"`
	TopP            *float64 `json:"topP,omitempty"`
	MaxOutputTokens *int     `json:"maxOutputTokens,omitempty"`
	StopSequences   []string `json:"stopSequences,omitempty"`
	CandidateCount  *int     `json:"candidateCount,omitempty"`
}

// GeminiRequest 是 generateContent / streamGenerateContent 的请求体。
type GeminiRequest struct {
	Contents          []GeminiContent         `json:"contents"`
	SystemInstruction *GeminiContent          `json:"systemInstruction,omitempty"`
	GenerationConfig  *GeminiGenerationConfig `json:"generationConfig,omitempty"`
	Tools             []GeminiTool            `json:"tools,omitempty"`
}

type GeminiTool struct {
	FunctionDeclarations []GeminiFunctionDeclaration `json:"functionDeclarations,omitempty"`
}

type GeminiFunctionDeclaration struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Parameters  any    `json:"parameters,omitempty"`
}

// ChatCompletionsToGeminiRequest 把 OpenAI chat/completions 请求体转成 Gemini 原生请求体。
func ChatCompletionsToGeminiRequest(body []byte) ([]byte, error) {
	var in struct {
		Messages    []ChatMessage   `json:"messages"`
		Tools       []ChatTool      `json:"tools"`
		Temperature *float64        `json:"temperature"`
		TopP        *float64        `json:"top_p"`
		MaxTokens   *int            `json:"max_tokens"`
		N           *int            `json:"n"`
		Stop        json.RawMessage `json:"stop"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, fmt.Errorf("decode chat completions request: %w", err)
	}
	if len(in.Messages) == 0 {
		return nil, fmt.Errorf("messages must contain at least one message")
	}

	out := GeminiRequest{}
	var systemParts []GeminiPart
	// toolCallNames 用于把 tool 消息的 tool_call_id 反查成函数名：
	// OpenAI 的 tool 消息只带 call_id，而 Gemini 的 functionResponse 需要函数名。
	toolCallNames := make(map[string]string)

	for _, msg := range in.Messages {
		role := strings.TrimSpace(strings.ToLower(msg.Role))
		switch role {
		case "system", "developer":
			systemParts = append(systemParts, extractChatMessageParts(msg)...)
		case "user":
			if parts := extractChatMessageParts(msg); len(parts) > 0 {
				out.Contents = append(out.Contents, GeminiContent{Role: "user", Parts: parts})
			}
		case "assistant":
			parts := extractChatMessageParts(msg)
			for _, tc := range msg.ToolCalls {
				fn := strings.TrimSpace(tc.Function.Name)
				if fn == "" {
					continue
				}
				if tc.ID != "" {
					toolCallNames[tc.ID] = fn
				}
				var args map[string]any
				if raw := strings.TrimSpace(tc.Function.Arguments); raw != "" {
					_ = json.Unmarshal([]byte(raw), &args)
				}
				parts = append(parts, GeminiPart{FunctionCall: &GeminiFunctionCall{Name: fn, Args: args}})
			}
			if len(parts) > 0 {
				out.Contents = append(out.Contents, GeminiContent{Role: "model", Parts: parts})
			}
		case "tool", "function":
			name := strings.TrimSpace(msg.Name)
			if name == "" {
				name = toolCallNames[msg.ToolCallID]
			}
			if name == "" {
				// 无法确定函数名时跳过：伪造名字会让模型收到错误的工具结果。
				continue
			}
			content := chatContentAsText(msg.Content)
			out.Contents = append(out.Contents, GeminiContent{
				Role: "user",
				Parts: []GeminiPart{{
					FunctionResponse: &GeminiFunctionResponse{
						Name:     name,
						Response: map[string]any{"content": content},
					},
				}},
			})
		default:
			// 未知 role 按 user 处理，避免整条请求被拒。
			if parts := extractChatMessageParts(msg); len(parts) > 0 {
				out.Contents = append(out.Contents, GeminiContent{Role: "user", Parts: parts})
			}
		}
	}

	if len(systemParts) > 0 {
		out.SystemInstruction = &GeminiContent{Role: "user", Parts: systemParts}
	}
	if len(out.Contents) == 0 {
		return nil, fmt.Errorf("no convertible messages in request")
	}

	cfg := &GeminiGenerationConfig{
		Temperature:     in.Temperature,
		TopP:            in.TopP,
		MaxOutputTokens: in.MaxTokens,
		CandidateCount:  in.N,
	}
	if stops := parseChatStopSequences(in.Stop); len(stops) > 0 {
		cfg.StopSequences = stops
	}
	out.GenerationConfig = cfg

	if len(in.Tools) > 0 {
		decls := make([]GeminiFunctionDeclaration, 0, len(in.Tools))
		for _, tool := range in.Tools {
			if tool.Type != "" && tool.Type != "function" {
				continue
			}
			if tool.Function == nil {
				continue
			}
			name := strings.TrimSpace(tool.Function.Name)
			if name == "" {
				continue
			}
			var params any
			if len(tool.Function.Parameters) > 0 {
				if err := json.Unmarshal(tool.Function.Parameters, &params); err == nil {
					params = SanitizeGeminiToolSchema(params)
				}
			}
			decls = append(decls, GeminiFunctionDeclaration{
				Name:        name,
				Description: tool.Function.Description,
				Parameters:  params,
			})
		}
		if len(decls) > 0 {
			out.Tools = []GeminiTool{{FunctionDeclarations: decls}}
		}
	}

	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("encode gemini request: %w", err)
	}
	return encoded, nil
}

// extractChatMessageParts 把 OpenAI message.Content（字符串或多模态数组）转成 Gemini parts。
func extractChatMessageParts(msg ChatMessage) []GeminiPart {
	raw := msg.Content
	if len(raw) == 0 {
		return nil
	}

	// 纯字符串内容。
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		if strings.TrimSpace(text) == "" {
			return nil
		}
		return []GeminiPart{{Text: text}}
	}

	// 多模态数组内容。
	var parts []ChatContentPart
	if err := json.Unmarshal(raw, &parts); err != nil {
		return nil
	}
	out := make([]GeminiPart, 0, len(parts))
	for _, part := range parts {
		switch strings.TrimSpace(part.Type) {
		case "text", "input_text", "output_text":
			if part.Text != "" {
				out = append(out, GeminiPart{Text: part.Text})
			}
		case "image_url":
			if inline := parseChatImagePart(part); inline != nil {
				out = append(out, GeminiPart{InlineData: inline})
			}
		}
	}
	return out
}

// chatContentAsText 把 Content 归一化成纯文本（tool 结果的常见形态）。
func chatContentAsText(raw json.RawMessage) string {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	var parts []ChatContentPart
	if err := json.Unmarshal(raw, &parts); err == nil {
		var b strings.Builder
		for _, part := range parts {
			b.WriteString(part.Text)
		}
		return b.String()
	}
	return string(raw)
}

// parseChatImagePart 解析 data: URL 形式的图片输入（Gemini inlineData 只接受 base64）。
func parseChatImagePart(part ChatContentPart) *GeminiInlineData {
	if part.ImageURL == nil {
		return nil
	}
	url := part.ImageURL.URL
	const prefix = "data:"
	if !strings.HasPrefix(url, prefix) {
		// 远端 http(s) 图片：Gemini inlineData 不支持服务端拉取，跳过而不是报错。
		return nil
	}
	rest := strings.TrimPrefix(url, prefix)
	semi := strings.Index(rest, ";base64,")
	if semi <= 0 {
		return nil
	}
	mime := rest[:semi]
	data := rest[semi+len(";base64,"):]
	if data == "" {
		return nil
	}
	return &GeminiInlineData{MIMEType: mime, Data: data}
}

func parseChatStopSequences(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		if strings.TrimSpace(single) != "" {
			return []string{single}
		}
		return nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err == nil {
		out := make([]string, 0, len(many))
		for _, s := range many {
			if strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func firstString(v any) string {
	s, _ := v.(string)
	return s
}

// SanitizeGeminiToolSchema 把 JSON Schema 形态的工具参数规整成 Gemini 可接受的形态。
//
// Gemini 的 schema 校验要求 type 是单个字符串，而 JSON Schema 允许
// `"type": ["null","string",…]`（任意类型联合）。实测上游（第三方 Gemini 兼容
// 网关）对 type 数组直接 400「Invalid request parameter」；官方端点的行为未
// 验证到差异，但统一规整对两边都安全：
//   - type 为数组 → 删除该键（无 type 的属性 = 任意值，模型可正常调用）
//   - items 为空对象 → 删除（空 schema items 同样是"任意值"语义）
//
// 其余键原样保留：实测 $schema / additionalProperties / minProperties /
// 根级 description 等未知键会被上游忽略而不是拒绝。
func SanitizeGeminiToolSchema(node any) any {
	switch v := node.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, val := range v {
			if key == "type" {
				if s, ok := val.(string); ok {
					out[key] = s
				}
				continue // 数组形态（任意类型联合）直接丢弃
			}
			if key == "items" {
				if m, ok := val.(map[string]any); ok && len(m) == 0 {
					continue // 空 items 丢弃
				}
			}
			out[key] = SanitizeGeminiToolSchema(val)
		}
		return out
	case []any:
		res := make([]any, len(v))
		for i, e := range v {
			res[i] = SanitizeGeminiToolSchema(e)
		}
		return res
	default:
		return node
	}
}
