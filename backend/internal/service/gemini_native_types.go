package service

// Gemini 原生协议的最小类型定义。
//
// 这些类型原先来自 internal/pkg/antigravity（该包已随 Antigravity 平台下线删除，
// openspec: remove-antigravity-platform）。gemini 平台的标准 /v1beta 供给只需要
// 解析请求里的 contents / systemInstruction 来计算摘要链，因此在此保留最小子集。

const (
	// GeminiDummyThoughtSignature 是 Gemini 兼容标记：客户端在多轮对话中
	// 回传的 thoughtSignature 若已失效（换号/缓存过期），用该值占位让上游重新生成。
	// 与 Google 官方 SDK 的 skip_thought_signature_validator 语义一致。
	GeminiDummyThoughtSignature = "skip_thought_signature_validator"
)

// GeminiNativeRequest 是 Gemini 原生 generateContent 请求的最小结构。
type GeminiNativeRequest struct {
	Contents          []GeminiNativeContent `json:"contents"`
	SystemInstruction *GeminiNativeContent  `json:"systemInstruction,omitempty"`
}

// GeminiNativeContent 是 Gemini 的一条消息。
type GeminiNativeContent struct {
	Role  string             `json:"role"` // user, model
	Parts []GeminiNativePart `json:"parts"`
}

// GeminiNativePart 是消息中的一个内容片段。
type GeminiNativePart struct {
	Text             string `json:"text,omitempty"`
	Thought          bool   `json:"thought,omitempty"`
	ThoughtSignature string `json:"thoughtSignature,omitempty"`
}
