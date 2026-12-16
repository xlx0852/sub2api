package service

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/klauspost/compress/zstd"
)

// openaiAttestationHeader 是 ChatGPT.app 的设备证明头。
// 网关只转发客户端自带值，绝不生成（需要客户端设备能力，见 app-server 的
// request_attestation 通道）。
const openaiAttestationHeader = "x-oai-attestation"

// openAIRequestCompressionHeader 是请求体压缩声明头。
const openAIRequestCompressionHeader = "Content-Encoding"

// openAIUpstreamZstdEncoder 是进程级共享的 zstd 编码器。
// klauspost/compress 的 Encoder 支持并发 EncodeAll，无需每次请求新建。
var openAIUpstreamZstdEncoder = func() *zstd.Encoder {
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedDefault))
	if err != nil {
		return nil
	}
	return enc
}()

// compressOpenAIUpstreamBodyZstd 压缩出站请求体并返回声明头值。
func compressOpenAIUpstreamBodyZstd(body []byte) ([]byte, string) {
	if len(body) == 0 || openAIUpstreamZstdEncoder == nil {
		return body, ""
	}
	compressed := openAIUpstreamZstdEncoder.EncodeAll(body, make([]byte, 0, len(body)/2))
	if len(compressed) == 0 {
		return body, ""
	}
	return compressed, "zstd"
}

// extractClientSessionID 从请求头中提取客户端原始的会话标识。
func extractClientSessionID(h http.Header) string {
	if v := strings.TrimSpace(h.Get("session-id")); v != "" {
		return v
	}
	return strings.TrimSpace(h.Get("session_id"))
}

// requestClientSessionID 从 gin 请求头提取客户端原始会话标识。
func requestClientSessionID(c *gin.Context) string {
	if c == nil || c.Request == nil {
		return ""
	}
	return extractClientSessionID(c.Request.Header)
}

// codexWindowIDSuffix 返回 window-id 中 `<thread>:` 之后的部分（如 `:3`）。
func codexWindowIDSuffix(raw string) string {
	idx := strings.LastIndexByte(strings.TrimSpace(raw), ':')
	if idx < 0 {
		return ":0"
	}
	suffix := strings.TrimSpace(raw[idx+1:])
	if suffix == "" {
		return ":0"
	}
	for _, r := range suffix {
		if r < '0' || r > '9' {
			return ":0"
		}
	}
	return ":" + suffix
}

// alignCodexTurnMetadataWithIsolatedSession 把会话元数据对齐到刚刚写进会话头的隔离值。
func alignCodexTurnMetadataWithIsolatedSession(h http.Header, isolatedSession, isolatedThread string, isolate func(string) string) {
	if h == nil {
		return
	}
	isolatedSession = strings.TrimSpace(isolatedSession)
	isolatedThread = strings.TrimSpace(isolatedThread)
	if isolatedSession == "" && isolatedThread == "" {
		return
	}
	if isolatedThread == "" {
		isolatedThread = isolatedSession
	}
	if isolatedSession == "" {
		isolatedSession = isolatedThread
	}
	if raw := strings.TrimSpace(h.Get("x-codex-window-id")); raw != "" {
		h.Set("x-codex-window-id", isolatedThread+codexWindowIDSuffix(raw))
	}
	raw := strings.TrimSpace(h.Get("x-codex-turn-metadata"))
	if raw == "" {
		return
	}
	var metadata map[string]any
	if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
		return
	}
	changed := false
	for key, value := range map[string]string{"session_id": isolatedSession, "thread_id": isolatedThread} {
		if original, _ := metadata[key].(string); strings.TrimSpace(original) != "" {
			metadata[key] = value
			changed = true
		}
	}
	if original, _ := metadata["window_id"].(string); strings.TrimSpace(original) != "" {
		metadata["window_id"] = isolatedThread + codexWindowIDSuffix(original)
		changed = true
	}
	if isolate != nil {
		for _, key := range []string{"parent_thread_id", "forked_from_thread_id"} {
			original, _ := metadata[key].(string)
			if strings.TrimSpace(original) == "" {
				continue
			}
			if isolated := strings.TrimSpace(isolate(original)); isolated != "" {
				metadata[key] = isolated
				changed = true
			}
		}
	}
	if !changed {
		return
	}
	if rebuilt, err := json.Marshal(metadata); err == nil {
		h.Set("x-codex-turn-metadata", string(rebuilt))
	}
}
