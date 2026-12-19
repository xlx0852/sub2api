package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func (s *OpenAIGatewayService) validateUpstreamBaseURL(raw string) (string, error) {
	return validateUpstreamBaseURLWithConfig(s.cfg, raw)
}

// buildOpenAIResponsesURL 组装 OpenAI Responses 端点。
// - base 以 /v1 结尾：追加 /responses
// - base 以其他版本段结尾（如 /v4）：追加 /responses
// - base 已是 /responses：原样返回
// - 其他情况：追加 /v1/responses
func buildOpenAIResponsesURL(base string) string {
	return buildOpenAIInferenceEndpointURL(base, "/v1/responses")
}

func trimOpenAIEncryptedReasoningItems(reqBody map[string]any) bool {
	if len(reqBody) == 0 {
		return false
	}

	inputValue, has := reqBody["input"]
	if !has {
		return false
	}

	switch input := inputValue.(type) {
	case []any:
		filtered := input[:0]
		changed := false
		for _, item := range input {
			nextItem, itemChanged, keep := sanitizeEncryptedReasoningInputItem(item)
			if itemChanged {
				changed = true
			}
			if !keep {
				continue
			}
			filtered = append(filtered, nextItem)
		}
		if !changed {
			return false
		}
		if len(filtered) == 0 {
			delete(reqBody, "input")
			return true
		}
		reqBody["input"] = filtered
		return true
	case []map[string]any:
		filtered := input[:0]
		changed := false
		for _, item := range input {
			nextItem, itemChanged, keep := sanitizeEncryptedReasoningInputItem(item)
			if itemChanged {
				changed = true
			}
			if !keep {
				continue
			}
			nextMap, ok := nextItem.(map[string]any)
			if !ok {
				filtered = append(filtered, item)
				continue
			}
			filtered = append(filtered, nextMap)
		}
		if !changed {
			return false
		}
		if len(filtered) == 0 {
			delete(reqBody, "input")
			return true
		}
		reqBody["input"] = filtered
		return true
	case map[string]any:
		nextItem, changed, keep := sanitizeEncryptedReasoningInputItem(input)
		if !changed {
			return false
		}
		if !keep {
			delete(reqBody, "input")
			return true
		}
		nextMap, ok := nextItem.(map[string]any)
		if !ok {
			return false
		}
		reqBody["input"] = nextMap
		return true
	default:
		return false
	}
}

func sanitizeEncryptedReasoningInputItem(item any) (next any, changed bool, keep bool) {
	inputItem, ok := item.(map[string]any)
	if !ok {
		return item, false, true
	}

	itemType, _ := inputItem["type"].(string)
	if strings.TrimSpace(itemType) != "reasoning" {
		return item, false, true
	}

	if _, has := inputItem["encrypted_content"]; has {
		delete(inputItem, "encrypted_content")
		changed = true
	}

	// xAI 422: "content": null breaks untagged enum deserialization.
	if v, has := inputItem["content"]; has && v == nil {
		delete(inputItem, "content")
		changed = true
	}

	if !changed {
		return item, false, true
	}
	if len(inputItem) == 1 {
		return nil, true, false
	}
	return inputItem, true, true
}

func IsOpenAIResponsesCompactPathForTest(c *gin.Context) bool {
	return isOpenAIResponsesCompactPath(c)
}

func OpenAICompactSessionSeedKeyForTest() string {
	return openAICompactSessionSeedKey
}

func NormalizeOpenAICompactRequestBodyForTest(body []byte) ([]byte, bool, error) {
	return normalizeOpenAICompactRequestBody(body)
}

func isOpenAIResponsesCompactPath(c *gin.Context) bool {
	suffix, err := openAIResponsesRequestPathSuffix(c)
	if err != nil {
		return false
	}
	return suffix == "/compact"
}

// isOpenAICompactUpstreamRequest is true when the upstream request should use
// compact endpoint semantics (legacy path or body-signal v2 bridged via /compact).
func isOpenAICompactUpstreamRequest(c *gin.Context) bool {
	return isOpenAIResponsesCompactPath(c) || IsOpenAIBodySignalCompactV2(c)
}

func normalizeOpenAICompactRequestBody(body []byte) ([]byte, bool, error) {
	if len(body) == 0 {
		return body, false, nil
	}

	normalized := []byte(`{}`)
	// Keep the current Codex /compact schema while still dropping request-scoped
	// fields such as prompt_cache_key, store, and stream.
	for _, field := range []string{
		"model",
		"input",
		"instructions",
		"tools",
		"parallel_tool_calls",
		"reasoning",
		"text",
		"previous_response_id",
	} {
		value := gjson.GetBytes(body, field)
		if !value.Exists() {
			continue
		}
		next, err := sjson.SetRawBytes(normalized, field, []byte(value.Raw))
		if err != nil {
			return body, false, fmt.Errorf("normalize compact body %s: %w", field, err)
		}
		normalized = next
	}

	// Legacy /responses/compact does not expect the v2 trigger item.
	stripped, err := stripCompactionTriggerFromOpenAIInput(normalized)
	if err != nil {
		return body, false, err
	}
	if !bytes.Equal(bytes.TrimSpace(body), bytes.TrimSpace(stripped)) {
		return stripped, true, nil
	}
	return body, false, nil
}

func resolveOpenAICompactSessionID(c *gin.Context) string {
	if c != nil {
		if sessionID := strings.TrimSpace(c.GetHeader("session_id")); sessionID != "" {
			return sessionID
		}
		if conversationID := strings.TrimSpace(c.GetHeader("conversation_id")); conversationID != "" {
			return conversationID
		}
		if seed, ok := c.Get(openAICompactSessionSeedKey); ok {
			if seedStr, ok := seed.(string); ok && strings.TrimSpace(seedStr) != "" {
				return strings.TrimSpace(seedStr)
			}
		}
	}
	return uuid.NewString()
}

// allowedOpenAIResponsesPathSuffixes is the closed allowlist of client-controlled
// path fragments that may be appended under /responses when building upstream URLs.
// Anything else is rejected at the gateway boundary (GHSA-vrxq-qm4h-6hgg).
var allowedOpenAIResponsesPathSuffixes = map[string]struct{}{
	"/compact":      {},
	"/input_tokens": {},
}

func normalizeOpenAIResponsesPathSuffix(suffix string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(suffix), "/")
	if trimmed == "" || trimmed == "/" {
		return "", nil
	}
	if !strings.HasPrefix(trimmed, "/") {
		return "", fmt.Errorf("invalid responses path suffix")
	}
	// Reject traversal / multi-segment injection early.
	if strings.Contains(trimmed, "//") || strings.Contains(trimmed, "\\") || strings.Contains(trimmed, "..") {
		return "", fmt.Errorf("invalid responses path suffix")
	}
	if strings.Count(trimmed, "/") != 1 {
		// Only single-segment suffixes are allowed (e.g. /compact).
		return "", fmt.Errorf("disallowed responses path suffix: %s", trimmed)
	}
	if _, ok := allowedOpenAIResponsesPathSuffixes[trimmed]; !ok {
		return "", fmt.Errorf("disallowed responses path suffix: %s", trimmed)
	}
	return trimmed, nil
}

func openAIResponsesRequestPathSuffix(c *gin.Context) (string, error) {
	// Body-signal v2 keeps the client path on /responses but forces upstream /compact.
	if force := openAICompactForceUpstreamSuffix(c); force != "" {
		return normalizeOpenAIResponsesPathSuffix(force)
	}
	if c == nil || c.Request == nil || c.Request.URL == nil {
		return "", nil
	}
	normalizedPath := strings.TrimRight(strings.TrimSpace(c.Request.URL.Path), "/")
	if normalizedPath == "" {
		return "", nil
	}
	idx := strings.LastIndex(normalizedPath, "/responses")
	if idx < 0 {
		return "", nil
	}
	suffix := normalizedPath[idx+len("/responses"):]
	return normalizeOpenAIResponsesPathSuffix(suffix)
}

func appendOpenAIResponsesRequestPathSuffix(baseURL, suffix string) (string, error) {
	trimmedBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	normalizedSuffix, err := normalizeOpenAIResponsesPathSuffix(suffix)
	if err != nil {
		return "", err
	}
	if trimmedBase == "" || normalizedSuffix == "" {
		return trimmedBase, nil
	}
	return trimmedBase + normalizedSuffix, nil
}

func (s *OpenAIGatewayService) replaceModelInResponseBody(body []byte, fromModel, toModel string) []byte {
	// 使用 gjson/sjson 精确替换 model 字段，避免全量 JSON 反序列化
	if m := gjson.GetBytes(body, "model"); m.Exists() && m.Str == fromModel {
		newBody, err := sjson.SetBytes(body, "model", toModel)
		if err != nil {
			return body
		}
		return newBody
	}
	return body
}

func getOpenAIReasoningEffortFromReqBody(reqBody map[string]any, requestedModel string) (value string, present bool) {
	if reqBody == nil {
		return "", false
	}

	// Primary: reasoning.effort
	if reasoning, ok := reqBody["reasoning"].(map[string]any); ok {
		if effort, ok := reasoning["effort"].(string); ok {
			return normalizeOpenAIReasoningEffortForModel(effort, requestedModel), true
		}
	}

	// Fallback: some clients may use a flat field.
	if effort, ok := reqBody["reasoning_effort"].(string); ok {
		return normalizeOpenAIReasoningEffortForModel(effort, requestedModel), true
	}

	return "", false
}

func deriveOpenAIReasoningEffortFromModel(model string) string {
	if strings.TrimSpace(model) == "" {
		return ""
	}

	modelID := strings.TrimSpace(model)
	if strings.Contains(modelID, "/") {
		parts := strings.Split(modelID, "/")
		modelID = parts[len(parts)-1]
	}

	parts := strings.FieldsFunc(strings.ToLower(modelID), func(r rune) bool {
		switch r {
		case '-', '_', ' ':
			return true
		default:
			return false
		}
	})
	if len(parts) == 0 {
		return ""
	}

	last := strings.TrimSpace(parts[len(parts)-1])
	if last == "" {
		return ""
	}
	normalized := normalizeReasoningEffortValue(last)
	// 模型后缀推导只识别已知档位；未知后缀（如 gpt-5-unknown）不产生记录值。
	switch normalized {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra":
		return normalized
	default:
		return ""
	}
}

type openAIRequestView struct {
	body               []byte
	Model              string
	Stream             bool
	PromptCacheKey     string
	PreviousResponseID string
	ServiceTier        string
	ReasoningEffort    string
	patches            []openAIRequestPatch
	patchesDisabled    bool
}

type openAIRequestPatch struct {
	path   string
	delete bool
	value  any
}

func newOpenAIRequestView(body []byte) openAIRequestView {
	if len(body) == 0 {
		return openAIRequestView{}
	}

	const (
		modelField uint8 = 1 << iota
		streamField
		promptCacheKeyField
		previousResponseIDField
		serviceTierField
		reasoningField
		allRequestViewFields = modelField | streamField | promptCacheKeyField |
			previousResponseIDField | serviceTierField | reasoningField
	)

	view := openAIRequestView{body: body}
	var seen uint8
	// parseRawJSONView reads body without copying; view keeps body alive for extracted strings.
	parseRawJSONView(body).ForEach(func(key, value gjson.Result) bool {
		switch key.Str {
		case "model":
			if seen&modelField == 0 {
				view.Model = strings.TrimSpace(value.String())
				seen |= modelField
			}
		case "stream":
			if seen&streamField == 0 {
				view.Stream = value.Bool()
				seen |= streamField
			}
		case "prompt_cache_key":
			if seen&promptCacheKeyField == 0 {
				view.PromptCacheKey = strings.TrimSpace(value.String())
				seen |= promptCacheKeyField
			}
		case "previous_response_id":
			if seen&previousResponseIDField == 0 {
				view.PreviousResponseID = strings.TrimSpace(value.String())
				seen |= previousResponseIDField
			}
		case "service_tier":
			if seen&serviceTierField == 0 {
				view.ServiceTier = strings.TrimSpace(value.String())
				seen |= serviceTierField
			}
		case "reasoning":
			if seen&reasoningField == 0 {
				view.ReasoningEffort = strings.TrimSpace(value.Get("effort").String())
				seen |= reasoningField
			}
		}
		return seen != allRequestViewFields
	})
	return view
}

// Decode 保留阶段一既有 full-map 行为；后续阶段会把调用点下沉到复杂分支。
func (v openAIRequestView) Decode(c *gin.Context) (map[string]any, error) {
	return getOpenAIRequestBodyMap(c, v.body)
}

func (v *openAIRequestView) MarkPatchSet(path string, value any) {
	if v == nil || v.patchesDisabled {
		return
	}
	path = strings.TrimSpace(path)
	if !isSimpleOpenAIRequestPatchPath(path) {
		v.DisablePatches()
		return
	}
	v.patches = append(v.patches, openAIRequestPatch{path: path, value: value})
}

func (v *openAIRequestView) MarkPatchDelete(path string) {
	if v == nil || v.patchesDisabled {
		return
	}
	path = strings.TrimSpace(path)
	if !isSimpleOpenAIRequestPatchPath(path) {
		v.DisablePatches()
		return
	}
	v.patches = append(v.patches, openAIRequestPatch{path: path, delete: true})
}

func isSimpleOpenAIRequestPatchPath(path string) bool {
	if path == "" || strings.ContainsRune(path, '\\') {
		return false
	}
	for _, part := range strings.Split(path, ".") {
		if strings.TrimSpace(part) == "" {
			return false
		}
	}
	return true
}

func (v *openAIRequestView) DisablePatches() {
	if v == nil {
		return
	}
	v.patchesDisabled = true
	v.patches = nil
}

func (v openAIRequestView) HasPatches() bool {
	return !v.patchesDisabled && len(v.patches) > 0
}

func (v openAIRequestView) ApplyPatches() ([]byte, error) {
	if v.patchesDisabled || len(v.patches) == 0 {
		return nil, errors.New("openai request patches disabled")
	}
	body := v.body
	for _, patch := range v.patches {
		var err error
		if patch.delete {
			body, err = sjson.DeleteBytes(body, patch.path)
		} else {
			body, err = sjson.SetBytes(body, patch.path, patch.value)
		}
		if err != nil {
			return nil, err
		}
	}
	return body, nil
}

func setOpenAIRequestMapPath(reqBody map[string]any, path string, value any) {
	path = strings.TrimSpace(path)
	if reqBody == nil || path == "" {
		return
	}
	parts := strings.Split(path, ".")
	current := reqBody
	for _, part := range parts[:len(parts)-1] {
		part = strings.TrimSpace(part)
		if part == "" {
			return
		}
		next, _ := current[part].(map[string]any)
		if next == nil {
			next = map[string]any{}
			current[part] = next
		}
		current = next
	}
	last := strings.TrimSpace(parts[len(parts)-1])
	if last != "" {
		current[last] = value
	}
}

func deleteOpenAIRequestMapPath(reqBody map[string]any, path string) {
	path = strings.TrimSpace(path)
	if reqBody == nil || path == "" {
		return
	}
	parts := strings.Split(path, ".")
	current := reqBody
	for _, part := range parts[:len(parts)-1] {
		part = strings.TrimSpace(part)
		if part == "" {
			return
		}
		next, _ := current[part].(map[string]any)
		if next == nil {
			return
		}
		current = next
	}
	last := strings.TrimSpace(parts[len(parts)-1])
	if last != "" {
		delete(current, last)
	}
}

func extractOpenAIRequestMetaFromBody(body []byte) (model string, stream bool, promptCacheKey string) {
	view := newOpenAIRequestView(body)
	return view.Model, view.Stream, view.PromptCacheKey
}

// clampOpenAIResponsesCallIDsInBody 扫描 input 数组中的 call_id，对超过上游
// 64 字符限制的值做确定性压缩；function_call 与对应 output 使用同一原始 ID
// 时会得到相同结果，配对保持。
func clampOpenAIResponsesCallIDsInBody(body []byte) ([]byte, bool, error) {
	if len(body) == 0 {
		return body, false, nil
	}
	input := gjson.GetBytes(body, "input")
	if !input.Exists() || !input.IsArray() {
		return body, false, nil
	}

	normalized := body
	changed := false
	for i, item := range input.Array() {
		if !item.IsObject() {
			continue
		}
		callID := item.Get("call_id")
		if !callID.Exists() || callID.Type != gjson.String {
			continue
		}
		raw := callID.String()
		fixed := clampOpenAIResponsesCallID(raw)
		if fixed == raw {
			continue
		}
		next, err := sjson.SetBytes(normalized, fmt.Sprintf("input.%d.call_id", i), fixed)
		if err != nil {
			return body, false, fmt.Errorf("clamp call_id at input[%d]: %w", i, err)
		}
		normalized = next
		changed = true
	}
	return normalized, changed, nil
}

func extractOpenAIReasoningEffortFromBody(body []byte, requestedModel string) *string {
	reasoningEffort := strings.TrimSpace(gjson.GetBytes(body, "reasoning.effort").String())
	if reasoningEffort == "" {
		reasoningEffort = strings.TrimSpace(gjson.GetBytes(body, "reasoning_effort").String())
	}
	if reasoningEffort != "" {
		normalized := normalizeOpenAIReasoningEffortForModel(reasoningEffort, requestedModel)
		if normalized == "" {
			return nil
		}
		return &normalized
	}

	value := deriveOpenAIReasoningEffortFromModel(requestedModel)
	if value == "" {
		return nil
	}
	return &value
}

func extractOpenAIServiceTier(reqBody map[string]any) *string {
	if reqBody == nil {
		return nil
	}
	raw, ok := reqBody["service_tier"].(string)
	if !ok {
		return nil
	}
	return normalizeOpenAIServiceTier(raw)
}

func extractOpenAIServiceTierFromBody(body []byte) *string {
	if len(body) == 0 {
		return nil
	}
	return normalizeOpenAIServiceTier(gjson.GetBytes(body, "service_tier").String())
}

// openAIServiceTierFromPayload 从单个响应载荷（JSON body 或 SSE data 行）读取 service_tier。
func openAIServiceTierFromPayload(payload []byte) *string {
	if len(payload) == 0 {
		return nil
	}
	for _, path := range []string{"service_tier", "response.service_tier", "data.service_tier"} {
		raw := gjson.GetBytes(payload, path)
		if !raw.Exists() {
			continue
		}
		if tier := normalizeOpenAIServiceTier(raw.String()); tier != nil {
			return tier
		}
	}
	return nil
}

// extractOpenAIUpstreamServiceTier 读取上游响应报告的实际 service tier，支持 JSON body
// 与 SSE 帧体两种形态。
//
// 为什么计费需要它：OpenAI Fast mode 在 ramp rate 限流下会把请求降级为标准速度并按标准价
// 计费，此时响应携带 service_tier: "default"（见 Fast mode 指南的 Ramp rate limit 一节）。
// 只依据请求体档位计费会把这部分降级请求按 Fast 价多收。
//
// SSE 形态下取「最后」一个帧的取值：response.created 也会带 service_tier，而只有终止帧
// （response.completed/done 等）才反映本次请求实际被服务的档位。
func extractOpenAIUpstreamServiceTier(body []byte) *string {
	if len(body) == 0 {
		return nil
	}
	if !bytes.Contains(body, []byte("data:")) {
		return openAIServiceTierFromPayload(body)
	}
	var tier *string
	for _, line := range bytes.Split(body, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		payload := bytes.TrimSpace(line[len("data:"):])
		if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
			continue
		}
		if t := openAIServiceTierFromPayload(payload); t != nil {
			tier = t
		}
	}
	if tier != nil {
		return tier
	}
	return openAIServiceTierFromPayload(body)
}

// captureOpenAIUpstreamServiceTier 只在终止事件上抽取档位。
//
// 流式热路径每帧都做 gjson 路径查找代价偏高，而 service_tier 只出现在带完整 response 对象
// 的终止事件里（response.completed/done/failed/incomplete/cancelled 等）。
func captureOpenAIUpstreamServiceTier(data []byte) *string {
	if len(data) < 32 {
		return nil
	}
	switch gjson.GetBytes(data, "type").String() {
	case "response.completed", "response.done", "response.failed",
		"response.incomplete", "response.cancelled", "response.canceled":
		return openAIServiceTierFromPayload(data)
	default:
		return nil
	}
}

// billedServiceTier 决定计费使用的档位：上游报告的实际档位优先，缺失时回退到请求档位。
func billedServiceTier(requested, reported *string) *string {
	if reported != nil {
		return reported
	}
	return requested
}

func normalizeOpenAIServiceTier(raw string) *string {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return nil
	}
	if value == "fast" {
		value = "priority"
	}
	// 放过 OpenAI 官方文档定义的所有合法 tier 值：priority/flex/auto/default/scale。
	// 对 Codex 客户端零影响（Codex 只发 priority 或 flex，见 codex-rs/core/src/client.rs），
	// 但能让直连 OpenAI SDK 的用户透传 auto/default/scale 以便抓包/调试。
	// 真未知值仍返回 nil，由 normalizeResponsesBodyServiceTier 从 body 中删除。
	switch value {
	case "priority", "flex", "auto", "default", "scale":
		return &value
	default:
		return nil
	}
}

// applyOpenAIFastPolicyToBody 归一化请求体的 service_tier 后再转发：
// 客户端别名（如 "fast"）收敛到上游可识别值（"priority"），按 Key 强制 Fast
// （forceFast，源自 API Key 的 ForceOpenAIFast）时写 priority。
// OpenAI Fast/Flex 管理员规则拦截已下线，不再有 filter/block/force_priority。
//
// Rationale for normalize: chat-completions / messages 入口在调用本函数之前
// 已经通过 normalizeResponsesBodyServiceTier 把 service_tier 归一化到了上游
// 可识别值；passthrough / native /responses 等入口没有这一前置步骤，若不在
// 此处归一化，"fast" 就会被原样透传到 OpenAI 上游导致 400/拒绝。把归一化
// 收敛到本函数，所有入口行为一致。
func (s *OpenAIGatewayService) resolveOpenAIFastPolicyMutation(
	ctx context.Context,
	account *Account,
	model string,
	rawTier string,
	forceFast bool,
) (setTier string, deleteTier bool, blockMsg string) {
	if forceFast {
		return OpenAIFastTierPriority, false, ""
	}
	normTier := normalizedOpenAIServiceTierValue(rawTier)
	if normTier == "" {
		return "", false, ""
	}
	// pass: normalize aliases (fast → priority)
	return normTier, false, ""
}

func (s *OpenAIGatewayService) applyOpenAIFastPolicyToBody(ctx context.Context, account *Account, model string, body []byte, forceFast bool) ([]byte, error) {
	if len(body) == 0 {
		return body, nil
	}
	rawTier := gjson.GetBytes(body, "service_tier").String()
	setTier, _, _ := s.resolveOpenAIFastPolicyMutation(ctx, account, model, rawTier, forceFast)
	if setTier == "" {
		return body, nil
	}
	if setTier == rawTier {
		return body, nil
	}
	updated, err := sjson.SetBytes(body, "service_tier", setTier)
	if err != nil {
		return body, fmt.Errorf("set service_tier on body: %w", err)
	}
	return updated, nil
}

func openAIRequestBodyMayContainImageInput(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	input := gjson.GetBytes(body, "input")
	messages := gjson.GetBytes(body, "messages.#-1")
	return openAIJSONValueMayContainImageInput(input) || openAIJSONValueMayContainImageInput(messages)
}

func openAIJSONValueMayContainImageInput(value gjson.Result) bool {
	if !value.Exists() {
		return false
	}
	if value.IsArray() {
		found := false
		value.ForEach(func(_, item gjson.Result) bool {
			if openAIJSONValueMayContainImageInput(item) {
				found = true
				return false
			}
			return true
		})
		return found
	}
	if value.IsObject() {
		if strings.TrimSpace(value.Get("type").String()) == "input_image" || value.Get("image_url").Exists() {
			return true
		}
		return openAIJSONValueMayContainImageInput(value.Get("content"))
	}
	return false
}

func openAIRequestBodyMayContainEmptyBase64InputImage(body []byte) bool {
	if len(body) == 0 || !openAIRequestBodyMayContainInputImageToken(body) {
		return false
	}
	input := gjson.GetBytes(body, "input")
	if !input.Exists() {
		return false
	}
	return openAIJSONValueMayContainEmptyBase64InputImage(input)
}

func openAIRequestBodyMayContainInputImageToken(body []byte) bool {
	if bytes.Contains(body, []byte("input_image")) {
		return true
	}
	// JSON 字符串任意字符都可能被 unicode escape，遇到 \u 时交给 gjson 解码后的结构扫描兜底。
	return bytes.Contains(body, []byte("\\u"))
}

func openAIJSONValueMayContainEmptyBase64InputImage(value gjson.Result) bool {
	if !value.Exists() {
		return false
	}
	if value.IsArray() {
		found := false
		value.ForEach(func(_, item gjson.Result) bool {
			if openAIJSONValueMayContainEmptyBase64InputImage(item) {
				found = true
				return false
			}
			return true
		})
		return found
	}
	if value.IsObject() {
		if strings.TrimSpace(value.Get("type").String()) == "input_image" && isEmptyBase64DataURI(value.Get("image_url").String()) {
			return true
		}
		return openAIJSONValueMayContainEmptyBase64InputImage(value.Get("content"))
	}
	return false
}

func sanitizeEmptyBase64InputImagesInOpenAIBody(body []byte) ([]byte, bool, error) {
	if !openAIRequestBodyMayContainEmptyBase64InputImage(body) {
		return body, false, nil
	}

	var reqBody map[string]any
	if err := json.Unmarshal(body, &reqBody); err != nil {
		return body, false, fmt.Errorf("sanitize request body: %w", err)
	}
	if !sanitizeEmptyBase64InputImagesInOpenAIRequestBodyMap(reqBody) {
		return body, false, nil
	}
	normalized, err := marshalOpenAIUpstreamJSON(reqBody)
	if err != nil {
		return body, false, fmt.Errorf("serialize sanitized request body: %w", err)
	}
	return normalized, true, nil
}

func sanitizeEmptyBase64InputImagesInOpenAIRequestBodyMap(reqBody map[string]any) bool {
	if reqBody == nil {
		return false
	}
	input, ok := reqBody["input"]
	if !ok {
		return false
	}
	normalizedInput, changed := sanitizeEmptyBase64InputImagesInOpenAIInput(input)
	if !changed {
		return false
	}
	reqBody["input"] = normalizedInput
	return true
}

func sanitizeEmptyBase64InputImagesInOpenAIInput(input any) (any, bool) {
	items, ok := input.([]any)
	if !ok {
		return input, false
	}

	normalizedItems := make([]any, 0, len(items))
	changed := false
	for _, item := range items {
		itemMap, ok := item.(map[string]any)
		if !ok {
			normalizedItems = append(normalizedItems, item)
			continue
		}
		if shouldDropEmptyBase64InputImagePart(itemMap) {
			changed = true
			continue
		}
		content, ok := itemMap["content"]
		if !ok {
			normalizedItems = append(normalizedItems, itemMap)
			continue
		}
		parts, ok := content.([]any)
		if !ok {
			normalizedItems = append(normalizedItems, itemMap)
			continue
		}

		normalizedParts := make([]any, 0, len(parts))
		itemChanged := false
		for _, part := range parts {
			if shouldDropEmptyBase64InputImagePart(part) {
				changed = true
				itemChanged = true
				continue
			}
			normalizedParts = append(normalizedParts, part)
		}
		if itemChanged {
			if len(normalizedParts) == 0 {
				continue
			}
			itemMap["content"] = normalizedParts
		}
		normalizedItems = append(normalizedItems, itemMap)
	}
	if !changed {
		return input, false
	}
	return normalizedItems, true
}

func shouldDropEmptyBase64InputImagePart(part any) bool {
	partMap, ok := part.(map[string]any)
	if !ok {
		return false
	}
	typeValue, _ := partMap["type"].(string)
	if strings.TrimSpace(typeValue) != "input_image" {
		return false
	}
	imageURL, _ := partMap["image_url"].(string)
	return isEmptyBase64DataURI(imageURL)
}

func isEmptyBase64DataURI(raw string) bool {
	if !strings.HasPrefix(raw, "data:") {
		return false
	}
	rest := strings.TrimPrefix(raw, "data:")
	semicolonIdx := strings.Index(rest, ";")
	if semicolonIdx < 0 {
		return false
	}
	rest = rest[semicolonIdx+1:]
	if !strings.HasPrefix(rest, "base64,") {
		return false
	}
	return strings.TrimSpace(strings.TrimPrefix(rest, "base64,")) == ""
}

func getOpenAIRequestBodyMap(_ *gin.Context, body []byte) (map[string]any, error) {
	var reqBody map[string]any
	if err := json.Unmarshal(body, &reqBody); err != nil {
		return nil, fmt.Errorf("parse request: %w", err)
	}
	return reqBody, nil
}

func extractOpenAIReasoningEffort(reqBody map[string]any, requestedModel string) *string {
	if value, present := getOpenAIReasoningEffortFromReqBody(reqBody, requestedModel); present {
		if value == "" {
			return nil
		}
		return &value
	}

	value := deriveOpenAIReasoningEffortFromModel(requestedModel)
	if value == "" {
		return nil
	}
	return &value
}

func normalizeOpenAIReasoningEffort(raw string) string {
	// 记录与上游字段都保留真实档位，不再把 max 折叠成 xhigh、也不丢弃
	// minimal/none/ultra。是否支持由模型注册表校验决定。
	return normalizeReasoningEffortValue(raw)
}

func normalizeOpenAIReasoningEffortForModel(raw, model string) string {
	// model 参数保留用于签名兼容；不再按模型白名单改写档位。
	_ = model
	return normalizeOpenAIReasoningEffort(raw)
}

// openAIModelSupportsMaxReasoningEffort 表示官方文档列出 max 推理档的家族：
// GPT-5.6 三档与 GPT-6 的 astra / 6.2 系 / 6.1 terra。ultra 仍只属于 gpt-6-astra。
func openAIModelSupportsMaxReasoningEffort(model string) bool {
	for _, prefix := range []string{
		"gpt-5.6-sol", "gpt-5.6-terra", "gpt-5.6-luna",
		"gpt-6-astra", "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-terra",
	} {
		if hasOpenAIModelPrefix(model, prefix) {
			return true
		}
	}
	return false
}

func hasOpenAIModelPrefix(model, prefix string) bool {
	normalized := canonicalizeOpenAIModelAliasSpelling(model)
	normalized = strings.TrimSuffix(normalized, "-openai-compact")
	return normalized == prefix || strings.HasPrefix(normalized, prefix+"-")
}
