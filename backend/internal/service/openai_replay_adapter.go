package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

type openAIReplayDecodedItem struct {
	item map[string]any
}

type openAIReplayAssociationIndex struct {
	callIDByKey map[string]string
	ambiguous   map[string]struct{}
}

func newOpenAIReplayAssociationIndex(items []openAIReplayDecodedItem) openAIReplayAssociationIndex {
	index := openAIReplayAssociationIndex{
		callIDByKey: make(map[string]string),
		ambiguous:   make(map[string]struct{}),
	}
	for _, decoded := range items {
		item := decoded.item
		if !isCodexToolCallContextItemType(strings.TrimSpace(stringValue(item["type"]))) {
			continue
		}
		callID := strings.TrimSpace(stringValue(item["call_id"]))
		id := strings.TrimSpace(stringValue(item["id"]))
		if callID == "" || id == "" {
			continue
		}
		index.add("exact:"+id, callID)
		if identity := openAIReplayPrivateItemIdentity(id); identity != "" {
			index.add("identity:"+identity, callID)
		}
	}
	return index
}

func (i openAIReplayAssociationIndex) add(key, callID string) {
	if key == "" || callID == "" {
		return
	}
	if _, conflict := i.ambiguous[key]; conflict {
		return
	}
	if previous, exists := i.callIDByKey[key]; exists && previous != callID {
		delete(i.callIDByKey, key)
		i.ambiguous[key] = struct{}{}
		return
	}
	i.callIDByKey[key] = callID
}

func (i openAIReplayAssociationIndex) resolve(item map[string]any) string {
	id := strings.TrimSpace(stringValue(item["id"]))
	if id == "" {
		return ""
	}
	if callID := i.callIDByKey["exact:"+id]; callID != "" {
		return callID
	}
	if identity := openAIReplayPrivateItemIdentity(id); identity != "" {
		return i.callIDByKey["identity:"+identity]
	}
	return ""
}

func openAIReplayPrivateItemIdentity(id string) string {
	trimmed := strings.TrimSpace(id)
	for _, prefix := range []string{"ctco_", "ctc_", "tsco_", "tsc_", "mcp_", "lc_"} {
		if strings.HasPrefix(trimmed, prefix) {
			return strings.TrimPrefix(trimmed, prefix)
		}
	}
	return trimmed
}

func cloneOpenAIReplayItem(item map[string]any) map[string]any {
	cloned := make(map[string]any, len(item))
	for key, value := range item {
		cloned[key] = value
	}
	return cloned
}

func isOpenAIReplayCallOutputType(typ string) bool {
	return isCodexToolCallOutputItemType(typ) || strings.TrimSpace(typ) == "local_shell_call_output"
}

func normalizeOpenAIReplayItem(item map[string]any) (map[string]any, bool) {
	typ := strings.TrimSpace(stringValue(item["type"]))
	switch typ {
	case "function_call", "tool_call", "local_shell_call", "tool_search_call", "custom_tool_call", "mcp_tool_call":
		return normalizeOpenAIReplayCall(item, typ)
	case "function_call_output", "local_shell_call_output", "tool_search_output", "custom_tool_call_output", "mcp_tool_call_output":
		return normalizeOpenAIReplayCallOutput(item)
	default:
		return item, true
	}
}

func normalizeOpenAIReplayCall(item map[string]any, typ string) (map[string]any, bool) {
	callID := strings.TrimSpace(stringValue(item["call_id"]))
	if callID == "" {
		return nil, false
	}
	name := strings.TrimSpace(stringValue(item["name"]))
	if name == "" {
		name = strings.TrimSpace(stringValue(item["tool_name"]))
	}
	if name == "" && typ == "local_shell_call" {
		name = "shell"
	}
	if name == "" {
		return nil, false
	}

	var rawArguments any
	switch typ {
	case "local_shell_call":
		rawArguments = item["arguments"]
		if rawArguments == nil {
			rawArguments = item["action"]
		}
	case "custom_tool_call":
		if rawInput, exists := item["input"]; exists {
			rawArguments = map[string]any{"input": rawInput}
		} else {
			rawArguments = item["arguments"]
		}
	default:
		rawArguments = item["arguments"]
	}
	arguments, ok := completeOpenAIReplayArguments(rawArguments)
	if !ok {
		return nil, false
	}

	adapted := map[string]any{
		"type":      "function_call",
		"call_id":   callID,
		"name":      name,
		"arguments": arguments,
	}
	if status := strings.TrimSpace(stringValue(item["status"])); status != "" {
		adapted["status"] = status
	}
	if id := strings.TrimSpace(stringValue(item["id"])); strings.HasPrefix(id, "fc") {
		adapted["id"] = id
	}
	return adapted, true
}

func normalizeOpenAIReplayCallOutput(item map[string]any) (map[string]any, bool) {
	callID := strings.TrimSpace(stringValue(item["call_id"]))
	if callID == "" {
		return nil, false
	}
	rawOutput, exists := item["output"]
	if !exists {
		return nil, false
	}
	output, ok := openAIReplayOutputValue(rawOutput)
	if !ok {
		return nil, false
	}
	// Item id is not the call/output link. Omitting it avoids private prefixes
	// and prevents ctc_x/ctco_x from collapsing to the same synthetic fc_x id.
	return map[string]any{
		"type":    "function_call_output",
		"call_id": callID,
		"output":  output,
	}, true
}

func completeOpenAIReplayArguments(raw any) (string, bool) {
	switch typed := raw.(type) {
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			// Partial stream snapshots often land with empty arguments. Prefer a
			// neutral object over dropping the whole function_call — without the
			// call, the next bridge turn ships a bare tool output and upstream
			// returns "No tool call found".
			return "{}", true
		}
		if json.Valid([]byte(trimmed)) {
			return typed, true
		}
		// Codex freeform tools (exec/apply_patch/js_repl) frequently put plain
		// text in arguments/input. Wrap as {"input": ...} so the call survives
		// standard-dialect replay the same way custom_tool_call does.
		encoded, err := json.Marshal(map[string]any{"input": typed})
		if err != nil || !json.Valid(encoded) {
			return "", false
		}
		return string(encoded), true
	case map[string]any, []any:
		encoded, err := json.Marshal(typed)
		if err != nil || !json.Valid(encoded) {
			return "", false
		}
		return string(encoded), true
	case nil:
		return "{}", true
	default:
		return "", false
	}
}

func openAIReplayOutputValue(raw any) (any, bool) {
	switch typed := raw.(type) {
	case string:
		return typed, true
	case []any:
		// Responses accepts structured function-call output content. Preserve it
		// instead of collapsing images/files into a lossy JSON string.
		return typed, true
	case nil:
		return nil, false
	default:
		return nil, false
	}
}

// normalizeOpenAIRejectedReplayPairAtIndex applies the replay adapter only to
// the explicitly rejected item and items sharing its call_id.
func normalizeOpenAIRejectedReplayPairAtIndex(body []byte, index int) ([]byte, bool, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var request map[string]any
	if err := decoder.Decode(&request); err != nil {
		return nil, false, fmt.Errorf("decode Responses retry body: %w", err)
	}
	input, ok := request["input"].([]any)
	if !ok || index < 0 || index >= len(input) {
		return nil, false, nil
	}
	target, ok := input[index].(map[string]any)
	if !ok {
		return nil, false, nil
	}
	targetType := strings.TrimSpace(stringValue(target["type"]))
	if !isCodexToolCallContextItemType(targetType) &&
		!isOpenAIReplayCallOutputType(targetType) {
		return nil, false, nil
	}
	decoded := make([]openAIReplayDecodedItem, 0, len(input))
	for _, raw := range input {
		if item, itemOK := raw.(map[string]any); itemOK {
			decoded = append(decoded, openAIReplayDecodedItem{item: item})
		}
	}
	associations := newOpenAIReplayAssociationIndex(decoded)
	targetCallID := strings.TrimSpace(stringValue(target["call_id"]))
	if targetCallID == "" && isOpenAIReplayCallOutputType(targetType) {
		targetCallID = associations.resolve(target)
		if targetCallID == "" {
			return nil, false, nil
		}
	}
	selected := make([]int, 0, 2)
	for i, raw := range input {
		item, itemOK := raw.(map[string]any)
		if !itemOK {
			continue
		}
		itemCallID := strings.TrimSpace(stringValue(item["call_id"]))
		if itemCallID == "" && isOpenAIReplayCallOutputType(strings.TrimSpace(stringValue(item["type"]))) {
			itemCallID = associations.resolve(item)
		}
		if i == index || (targetCallID != "" && itemCallID == targetCallID) {
			selected = append(selected, i)
		}
	}
	if len(selected) == 0 {
		return nil, false, nil
	}

	nextInput := append([]any(nil), input...)
	changed := false
	for _, i := range selected {
		item := cloneOpenAIReplayItem(input[i].(map[string]any))
		if strings.TrimSpace(stringValue(item["call_id"])) == "" &&
			isOpenAIReplayCallOutputType(strings.TrimSpace(stringValue(item["type"]))) {
			if resolvedCallID := associations.resolve(item); resolvedCallID != "" {
				item["call_id"] = resolvedCallID
			}
		}
		normalized, keep := normalizeOpenAIReplayItem(item)
		if !keep {
			return nil, false, nil
		}
		if !reflect.DeepEqual(item, normalized) {
			changed = true
		}
		nextInput[i] = normalized
	}
	if !changed {
		return nil, false, nil
	}
	request["input"] = nextInput
	encoded, err := json.Marshal(request)
	if err != nil {
		return nil, false, fmt.Errorf("encode Responses retry body: %w", err)
	}
	return encoded, true, nil
}

// normalizeOpenAIRejectedReplayPairByCallID repairs only an explicitly
// rejected call/output pair. It deliberately refuses true orphan outputs:
// without a real call item there is no safe context to fabricate.
func normalizeOpenAIRejectedReplayPairByCallID(body []byte, callID string) ([]byte, bool, error) {
	callID = strings.TrimSpace(callID)
	if callID == "" {
		return nil, false, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var request map[string]any
	if err := decoder.Decode(&request); err != nil {
		return nil, false, fmt.Errorf("decode Responses retry body: %w", err)
	}
	input, ok := request["input"].([]any)
	if !ok {
		return nil, false, nil
	}

	directCalls := make([]int, 0, 1)
	itemIDAliasCalls := make([]int, 0, 1)
	prefixAliasCalls := make([]int, 0, 1)
	exactOutputs := make([]int, 0, 1)
	prefixAliasOutputs := make([]int, 0, 1)
	for i, raw := range input {
		item, itemOK := raw.(map[string]any)
		if !itemOK {
			continue
		}
		typ := strings.TrimSpace(stringValue(item["type"]))
		itemCallID := strings.TrimSpace(stringValue(item["call_id"]))
		if isCodexToolCallContextItemType(typ) {
			switch {
			case itemCallID == callID:
				directCalls = append(directCalls, i)
			case strings.TrimSpace(stringValue(item["id"])) == callID:
				itemIDAliasCalls = append(itemIDAliasCalls, i)
			case openAIReplayCallIDPrefixEquivalent(itemCallID, callID):
				prefixAliasCalls = append(prefixAliasCalls, i)
			}
		}
		if isOpenAIReplayCallOutputType(typ) {
			if itemCallID == callID {
				exactOutputs = append(exactOutputs, i)
			} else if openAIReplayCallIDPrefixEquivalent(itemCallID, callID) {
				prefixAliasOutputs = append(prefixAliasOutputs, i)
			}
		}
	}

	callIndex := -1
	effectiveCallID := ""
	selectedOutputs := exactOutputs
	rewriteCallID := false
	switch {
	case len(directCalls) == 1:
		callIndex = directCalls[0]
		effectiveCallID = callID
		// Compatibility layers often report the canonical fc_* id while the
		// client-side output still carries the original call_* association key
		// (or vice versa). Prefer exact outputs, then fall back to a unique
		// prefix-equivalent output so the pair can still be repaired.
		if len(selectedOutputs) == 0 && len(prefixAliasOutputs) > 0 {
			selectedOutputs = prefixAliasOutputs
			rewriteCallID = true
		}
	case len(directCalls) > 1:
		return nil, false, nil
	case len(itemIDAliasCalls) == 1:
		callIndex = itemIDAliasCalls[0]
		effectiveCallID = strings.TrimSpace(stringValue(input[callIndex].(map[string]any)["call_id"]))
		if len(selectedOutputs) == 0 && len(prefixAliasOutputs) > 0 {
			selectedOutputs = prefixAliasOutputs
			rewriteCallID = true
		}
	case len(itemIDAliasCalls) > 1:
		return nil, false, nil
	case len(prefixAliasCalls) == 1:
		callIndex = prefixAliasCalls[0]
		// The rejecting compatibility layer already canonicalized call_ to fc_.
		// Retry one outbound copy with that exact key, updating both sides of the
		// pair. The client-visible history remains untouched.
		effectiveCallID = callID
		selectedOutputs = prefixAliasOutputs
		if len(selectedOutputs) == 0 {
			// Error reported fc_X while both call and output still use call_X.
			selectedOutputs = exactOutputs
		}
		rewriteCallID = true
	default:
		return nil, false, nil
	}
	if callIndex < 0 || effectiveCallID == "" || len(selectedOutputs) == 0 {
		return nil, false, nil
	}
	selected := append([]int{callIndex}, selectedOutputs...)

	nextInput := append([]any(nil), input...)
	changed := false
	for _, i := range selected {
		item := cloneOpenAIReplayItem(input[i].(map[string]any))
		if rewriteCallID || isOpenAIReplayCallOutputType(strings.TrimSpace(stringValue(item["type"]))) {
			item["call_id"] = effectiveCallID
		}
		normalized, keep := normalizeOpenAIReplayItem(item)
		if !keep {
			return nil, false, nil
		}
		if !reflect.DeepEqual(item, normalized) {
			changed = true
		}
		nextInput[i] = normalized
	}
	if !changed {
		return nil, false, nil
	}
	request["input"] = nextInput
	encoded, err := json.Marshal(request)
	if err != nil {
		return nil, false, fmt.Errorf("encode Responses retry body: %w", err)
	}
	return encoded, true, nil
}

func openAIReplayCallIDPrefixEquivalent(left, right string) bool {
	leftPrefix, leftSuffix := splitOpenAIReplayCallIDPrefix(left)
	rightPrefix, rightSuffix := splitOpenAIReplayCallIDPrefix(right)
	return leftSuffix != "" && leftSuffix == rightSuffix && leftPrefix != rightPrefix
}

func splitOpenAIReplayCallIDPrefix(callID string) (string, string) {
	trimmed := strings.TrimSpace(callID)
	for _, prefix := range []string{"call_", "fc_"} {
		if strings.HasPrefix(trimmed, prefix) {
			return prefix, strings.TrimPrefix(trimmed, prefix)
		}
	}
	return "", trimmed
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	if s, ok := value.(string); ok {
		return s
	}
	return fmt.Sprint(value)
}
