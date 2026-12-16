package service

import (
	"bytes"
	"encoding/json"
)

// unsupportedOpenAIToolSchemaKeys 是 OpenAI 严格 JSON Schema 编译器不支持、
// 会在请求时报 invalid_json_schema 的关键字（常见于客户端自带工具的
// input[].tools[].parameters）。
//
// 只删这些约束类关键字，保留 type / properties / required / items / enum /
// anyOf / oneOf / allOf / additionalProperties 等 OpenAI 支持的结构。
var unsupportedOpenAIToolSchemaKeys = map[string]struct{}{
	"uniqueItems":           {},
	"if":                    {},
	"then":                  {},
	"else":                  {},
	"patternProperties":     {},
	"propertyNames":         {},
	"dependentRequired":     {},
	"dependentSchemas":      {},
	"dependencies":          {},
	"contains":              {},
	"minContains":           {},
	"maxContains":           {},
	"unevaluatedProperties": {},
	"unevaluatedItems":      {},
	"contentEncoding":       {},
	"contentMediaType":      {},
	"contentSchema":         {},
	"prefixItems":           {},
}

// sanitizeOpenAIResponsesToolSchemas 递归删除工具参数 schema 中 OpenAI 严格
// schema 编译器不支持的关键字。
//
// 只在请求体确实包含任一待删关键字时解析并重写；其它请求保持原始字节不变，
// 避免无谓的整包解码改变数字精度或字段顺序。
func sanitizeOpenAIResponsesToolSchemas(body []byte) ([]byte, bool, error) {
	if len(body) == 0 || !bodyContainsAnySchemaKey(body) {
		return body, false, nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		// 非法 JSON 交给既有错误处理路径，不在这里改变行为。
		return body, false, nil
	}
	changed := walkToolSchemaContainers(root)
	if !changed {
		return body, false, nil
	}
	out, err := marshalOpenAIUpstreamJSON(root)
	if err != nil {
		return body, false, err
	}
	return out, true, nil
}

func bodyContainsAnySchemaKey(body []byte) bool {
	for key := range unsupportedOpenAIToolSchemaKeys {
		if bytes.Contains(body, []byte(`"`+key+`"`)) {
			return true
		}
	}
	return false
}

// walkToolSchemaContainers 递归寻找 tools / functions 容器并清洗其参数 schema。
func walkToolSchemaContainers(node any) bool {
	switch v := node.(type) {
	case map[string]any:
		changed := false
		for key, val := range v {
			switch key {
			case "tools", "functions":
				if arr, ok := val.([]any); ok {
					for _, item := range arr {
						m, ok := item.(map[string]any)
						if !ok {
							continue
						}
						if sanitizeToolDefinition(m) {
							changed = true
						}
						// namespace 等嵌套工具容器。
						if walkToolSchemaContainers(m) {
							changed = true
						}
					}
					continue
				}
				fallthrough
			default:
				if walkToolSchemaContainers(val) {
					changed = true
				}
			}
		}
		return changed
	case []any:
		changed := false
		for _, item := range v {
			if walkToolSchemaContainers(item) {
				changed = true
			}
		}
		return changed
	default:
		return false
	}
}

// sanitizeToolDefinition 清洗单个工具定义，兼容 Responses 的 parameters
// 与 Chat Completions 的 function.parameters 两种写法。
func sanitizeToolDefinition(tool map[string]any) bool {
	if params, ok := tool["parameters"].(map[string]any); ok {
		return removeUnsupportedToolSchemaKeys(params)
	}
	if fn, ok := tool["function"].(map[string]any); ok {
		if params, ok := fn["parameters"].(map[string]any); ok {
			return removeUnsupportedToolSchemaKeys(params)
		}
	}
	return false
}

func removeUnsupportedToolSchemaKeys(node any) bool {
	switch v := node.(type) {
	case map[string]any:
		changed := false
		for key := range unsupportedOpenAIToolSchemaKeys {
			if _, ok := v[key]; ok {
				delete(v, key)
				changed = true
			}
		}
		for _, val := range v {
			if removeUnsupportedToolSchemaKeys(val) {
				changed = true
			}
		}
		return changed
	case []any:
		changed := false
		for _, item := range v {
			if removeUnsupportedToolSchemaKeys(item) {
				changed = true
			}
		}
		return changed
	default:
		return false
	}
}
