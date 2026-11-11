package apicompat

import (
	"encoding/json"
	"testing"
)

// 锁定 OpenAI chat/completions ⇄ Gemini 原生协议的转换契约。
// 供 /v1/chat/completions 承载 gemini 供给时使用。

func TestChatCompletionsToGeminiRequest_BasicText(t *testing.T) {
	in := []byte(`{
		"model":"gemini-4-argon",
		"messages":[
			{"role":"system","content":"You are terse."},
			{"role":"user","content":"hi"}
		],
		"temperature":0.3,
		"max_tokens":128
	}`)

	out, err := ChatCompletionsToGeminiRequest(in)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}

	var got GeminiRequest
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if got.SystemInstruction == nil || len(got.SystemInstruction.Parts) != 1 ||
		got.SystemInstruction.Parts[0].Text != "You are terse." {
		t.Fatalf("systemInstruction = %+v", got.SystemInstruction)
	}
	if len(got.Contents) != 1 || got.Contents[0].Role != "user" ||
		got.Contents[0].Parts[0].Text != "hi" {
		t.Fatalf("contents = %+v", got.Contents)
	}
	if got.GenerationConfig == nil ||
		got.GenerationConfig.Temperature == nil || *got.GenerationConfig.Temperature != 0.3 ||
		got.GenerationConfig.MaxOutputTokens == nil || *got.GenerationConfig.MaxOutputTokens != 128 {
		t.Fatalf("generationConfig = %+v", got.GenerationConfig)
	}
}

func TestChatCompletionsToGeminiRequest_AssistantBecomesModel(t *testing.T) {
	in := []byte(`{"messages":[
		{"role":"user","content":"a"},
		{"role":"assistant","content":"b"},
		{"role":"user","content":"c"}
	]}`)
	out, err := ChatCompletionsToGeminiRequest(in)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	var got GeminiRequest
	_ = json.Unmarshal(out, &got)
	if len(got.Contents) != 3 {
		t.Fatalf("contents=%d want 3", len(got.Contents))
	}
	if got.Contents[1].Role != "model" {
		t.Fatalf("assistant role mapped to %q, want model", got.Contents[1].Role)
	}
}

func TestChatCompletionsToGeminiRequest_ToolsAndToolCalls(t *testing.T) {
	in := []byte(`{
		"messages":[
			{"role":"user","content":"read file"},
			{"role":"assistant","content":null,"tool_calls":[
				{"id":"call_1","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"a.go\"}"}}
			]},
			{"role":"tool","tool_call_id":"call_1","content":"package main"}
		],
		"tools":[{"type":"function","function":{
			"name":"read_file","description":"Read a file",
			"parameters":{"type":"object","properties":{"path":{"type":"string"}}}
		}}]
	}`)

	out, err := ChatCompletionsToGeminiRequest(in)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	var got GeminiRequest
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(got.Tools) != 1 || len(got.Tools[0].FunctionDeclarations) != 1 {
		t.Fatalf("tools = %+v", got.Tools)
	}
	if got.Tools[0].FunctionDeclarations[0].Name != "read_file" {
		t.Fatalf("tool name = %q", got.Tools[0].FunctionDeclarations[0].Name)
	}

	// 必须有一条 functionCall（来自 assistant.tool_calls）和一条 functionResponse（来自 tool 消息）。
	var sawCall, sawResponse bool
	for _, content := range got.Contents {
		for _, part := range content.Parts {
			if part.FunctionCall != nil && part.FunctionCall.Name == "read_file" {
				sawCall = true
				if part.FunctionCall.Args["path"] != "a.go" {
					t.Fatalf("functionCall args = %+v", part.FunctionCall.Args)
				}
			}
			if part.FunctionResponse != nil {
				sawResponse = true
				// tool_call_id → 函数名反查必须成功，否则模型收到错误的工具结果。
				if part.FunctionResponse.Name != "read_file" {
					t.Fatalf("functionResponse name = %q, want read_file", part.FunctionResponse.Name)
				}
			}
		}
	}
	if !sawCall || !sawResponse {
		t.Fatalf("sawCall=%v sawResponse=%v", sawCall, sawResponse)
	}
}

func TestChatCompletionsToGeminiRequest_MultimodalImage(t *testing.T) {
	in := []byte(`{"messages":[{"role":"user","content":[
		{"type":"text","text":"what is this"},
		{"type":"image_url","image_url":{"url":"data:image/png;base64,iVBORw0KGgo="}}
	]}]}`)
	out, err := ChatCompletionsToGeminiRequest(in)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	var got GeminiRequest
	_ = json.Unmarshal(out, &got)
	parts := got.Contents[0].Parts
	if len(parts) != 2 {
		t.Fatalf("parts=%d want 2", len(parts))
	}
	if parts[0].Text != "what is this" {
		t.Fatalf("text part = %q", parts[0].Text)
	}
	if parts[1].InlineData == nil || parts[1].InlineData.MIMEType != "image/png" {
		t.Fatalf("inlineData = %+v", parts[1].InlineData)
	}
}

func TestChatCompletionsToGeminiRequest_EmptyMessagesRejected(t *testing.T) {
	if _, err := ChatCompletionsToGeminiRequest([]byte(`{"messages":[]}`)); err == nil {
		t.Fatal("expected error for empty messages")
	}
}

func TestGeminiToChatCompletionsResponse_Text(t *testing.T) {
	body := []byte(`{
		"candidates":[{"content":{"role":"model","parts":[{"text":"hello"}]},"finishReason":"STOP"}],
		"usageMetadata":{"promptTokenCount":12,"candidatesTokenCount":3,"totalTokenCount":15},
		"modelVersion":"gemini-4-argon","responseId":"resp_1"
	}`)

	out, err := GeminiToChatCompletionsResponse(body, "gemini-4-argon")
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	var got struct {
		Object  string `json:"object"`
		Choices []struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Object != "chat.completion" {
		t.Fatalf("object = %q", got.Object)
	}
	if len(got.Choices) != 1 || got.Choices[0].Message.Content != "hello" {
		t.Fatalf("choices = %+v", got.Choices)
	}
	if got.Choices[0].FinishReason != "stop" {
		t.Fatalf("finish_reason = %q", got.Choices[0].FinishReason)
	}
	if got.Usage.PromptTokens != 12 || got.Usage.CompletionTokens != 3 {
		t.Fatalf("usage = %+v", got.Usage)
	}
}

func TestGeminiToChatCompletionsResponse_ToolCall(t *testing.T) {
	body := []byte(`{
		"candidates":[{"content":{"role":"model","parts":[
			{"functionCall":{"name":"read_file","args":{"path":"a.go"}}}
		]},"finishReason":"STOP"}],
		"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5}
	}`)
	out, err := GeminiToChatCompletionsResponse(body, "m")
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	var got struct {
		Choices []struct {
			Message struct {
				ToolCalls []struct {
					Type     string `json:"type"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Choices) != 1 || len(got.Choices[0].Message.ToolCalls) != 1 {
		t.Fatalf("tool_calls = %+v", got.Choices)
	}
	tc := got.Choices[0].Message.ToolCalls[0]
	if tc.Type != "function" || tc.Function.Name != "read_file" {
		t.Fatalf("tool call = %+v", tc)
	}
	if tc.Function.Arguments != `{"path":"a.go"}` {
		t.Fatalf("arguments = %q", tc.Function.Arguments)
	}
}

func TestGeminiToChatCompletionChunk_RoleOnFirstOnly(t *testing.T) {
	body := []byte(`{"candidates":[{"content":{"role":"model","parts":[{"text":"hi"}]}}]}`)

	first, err := GeminiToChatCompletionChunk(body, "m", true, nil, nil)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	var fc struct {
		Choices []struct {
			Delta map[string]any `json:"delta"`
		} `json:"choices"`
	}
	_ = json.Unmarshal(first, &fc)
	if fc.Choices[0].Delta["role"] != "assistant" {
		t.Fatalf("first chunk should carry role, got %+v", fc.Choices[0].Delta)
	}
	if fc.Choices[0].Delta["content"] != "hi" {
		t.Fatalf("content = %+v", fc.Choices[0].Delta)
	}

	later, err := GeminiToChatCompletionChunk(body, "m", false, nil, nil)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	var lc struct {
		Choices []struct {
			Delta map[string]any `json:"delta"`
		} `json:"choices"`
	}
	_ = json.Unmarshal(later, &lc)
	if _, hasRole := lc.Choices[0].Delta["role"]; hasRole {
		t.Fatalf("later chunk must not repeat role: %+v", lc.Choices[0].Delta)
	}
}

func TestGeminiToChatCompletionChunk_FinishReasonAndUsage(t *testing.T) {
	body := []byte(`{
		"candidates":[{"content":{"role":"model","parts":[]},"finishReason":"MAX_TOKENS"}],
		"usageMetadata":{"promptTokenCount":9,"candidatesTokenCount":4,"totalTokenCount":13}
	}`)
	out, err := GeminiToChatCompletionChunk(body, "m", false, nil, nil)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	var got struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			TotalTokens int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Choices[0].FinishReason != "length" {
		t.Fatalf("finish_reason = %q, want length", got.Choices[0].FinishReason)
	}
	if got.Usage.TotalTokens != 13 {
		t.Fatalf("usage = %+v", got.Usage)
	}
}

func TestMapGeminiFinishReason(t *testing.T) {
	cases := map[string]string{
		"STOP":       "stop",
		"MAX_TOKENS": "length",
		"SAFETY":     "content_filter",
		"":           "",
	}
	for in, want := range cases {
		if got := mapGeminiFinishReason(in); got != want {
			t.Fatalf("%q -> %q, want %q", in, got, want)
		}
	}
}

// 工具 schema 里的 type 数组（任意类型联合）会被上游 400 拒绝，必须规整。
// 来源：REA MCP 工具声明 "type":["null","boolean",…,"string"]，实测 o10 直接拒绝。
func TestChatCompletionsToGeminiRequest_SanitizesToolSchemaTypeArrays(t *testing.T) {
	in := []byte(`{
		"messages":[{"role":"user","content":"hi"}],
		"tools":[{"type":"function","function":{
			"name":"analyze","description":"d",
			"parameters":{
				"$schema":"https://json-schema.org/draft/2020-12/schema",
				"type":"object",
				"properties":{
					"source_paths":{"type":"array","items":{"items":{},"type":["null","boolean","object","array","number","string"]}},
					"count":{"type":["null","integer"]},
					"plain":{"type":"string"}
				}
			}
		}}]
	}`)
	out, err := ChatCompletionsToGeminiRequest(in)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	var got GeminiRequest
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	decl := got.Tools[0].FunctionDeclarations[0]
	props := decl.Parameters.(map[string]any)["properties"].(map[string]any)

	sp := props["source_paths"].(map[string]any)
	if sp["type"] != "array" {
		t.Fatalf("source_paths.type = %v, want \"array\"（外层 type 是合法字符串，必须保留）", sp["type"])
	}
	inner, has := sp["items"].(map[string]any)
	if !has || len(inner) != 0 {
		t.Fatalf("source_paths.items = %v, want 空对象（内层 type 数组与空 items 被删除后仅剩空壳）", sp["items"])
	}
	if cnt, ok := props["count"].(map[string]any); !ok || len(cnt) != 0 {
		t.Fatalf("count = %v, want 空对象（type 数组被删除后只剩无类型属性）", props["count"])
	}
	plain := props["plain"].(map[string]any)
	if plain["type"] != "string" {
		t.Fatalf("plain.type = %v, want string", plain["type"])
	}
	if got.Tools[0].FunctionDeclarations[0].Parameters.(map[string]any)["$schema"] == nil {
		t.Fatal("$schema 等未知键应原样保留（上游忽略而非拒绝）")
	}
}

// 并行工具调用分属不同 SSE chunk 时，index 必须跨 chunk 累加：
// ai-sdk 等客户端按 delta.index 累积，每个 chunk 都从 0 计数会让调用互相覆盖。
func TestGeminiToChatCompletionChunk_ToolCallIndexPersistsAcrossChunks(t *testing.T) {
	chunkA := []byte(`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"Read","args":{"file_path":"a.go"}}}]}}]}`)
	chunkB := []byte(`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"Bash","args":{"command":"ls"}}}]}}]}`)
	chunkC := []byte(`{"candidates":[{"content":{"parts":[]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":2}}`)

	idx := 0
	seen := false
	a, err := GeminiToChatCompletionChunk(chunkA, "m", true, &idx, &seen)
	if err != nil {
		t.Fatalf("chunkA: %v", err)
	}
	b, err := GeminiToChatCompletionChunk(chunkB, "m", false, &idx, &seen)
	if err != nil {
		t.Fatalf("chunkB: %v", err)
	}
	c, err := GeminiToChatCompletionChunk(chunkC, "m", false, &idx, &seen)
	if err != nil {
		t.Fatalf("chunkC: %v", err)
	}

	type wire struct {
		Choices []struct {
			Delta struct {
				ToolCalls []struct {
					Index     int    `json:"index"`
					ID        string `json:"id"`
					Function  struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"delta"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	var wa, wb, wc wire
	_ = json.Unmarshal(a, &wa)
	_ = json.Unmarshal(b, &wb)
	_ = json.Unmarshal(c, &wc)

	if len(wa.Choices[0].Delta.ToolCalls) != 1 || wa.Choices[0].Delta.ToolCalls[0].Index != 0 {
		t.Fatalf("chunkA tool call = %+v", wa.Choices[0].Delta.ToolCalls)
	}
	if wa.Choices[0].Delta.ToolCalls[0].Function.Arguments != `{"file_path":"a.go"}` {
		t.Fatalf("chunkA args = %q", wa.Choices[0].Delta.ToolCalls[0].Function.Arguments)
	}
	if len(wb.Choices[0].Delta.ToolCalls) != 1 || wb.Choices[0].Delta.ToolCalls[0].Index != 1 {
		t.Fatalf("chunkB tool call index must be 1 (跨 chunk 累加), got %+v", wb.Choices[0].Delta.ToolCalls)
	}
	if wb.Choices[0].Delta.ToolCalls[0].ID == wa.Choices[0].Delta.ToolCalls[0].ID {
		t.Fatal("两个工具调用的 id 不能相同")
	}
	if wc.Choices[0].FinishReason != "tool_calls" {
		t.Fatalf("finish_reason = %q, want tool_calls（本轮以工具调用收尾）", wc.Choices[0].FinishReason)
	}
}

// 无参工具调用必须输出空对象 arguments，而不是 "null"。
func TestGeminiToChatCompletionChunk_NullArgsBecomeEmptyObject(t *testing.T) {
	body := []byte(`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"TodoRead"}}]},"finishReason":"STOP"}]}`)
	idx := 0
	seen := false
	out, err := GeminiToChatCompletionChunk(body, "m", false, &idx, &seen)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if !seen {
		t.Fatal("toolCallSeen must be set")
	}
	var got struct {
		Choices []struct {
			Delta struct {
				ToolCalls []struct {
					Function struct {
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"delta"`
		} `json:"choices"`
	}
	_ = json.Unmarshal(out, &got)
	args := got.Choices[0].Delta.ToolCalls[0].Function.Arguments
	if args != "{}" {
		t.Fatalf("arguments = %q, want {}", args)
	}
}

// 非流式路径：以工具调用收尾时 finish_reason 是 tool_calls。
func TestGeminiToChatCompletionsResponse_ToolCallFinishReason(t *testing.T) {
	body := []byte(`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"f","args":{}}}]},"finishReason":"STOP"}]}`)
	out, err := GeminiToChatCompletionsResponse(body, "m")
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	var got struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	_ = json.Unmarshal(out, &got)
	if got.Choices[0].FinishReason != "tool_calls" {
		t.Fatalf("finish_reason = %q, want tool_calls", got.Choices[0].FinishReason)
	}
}
