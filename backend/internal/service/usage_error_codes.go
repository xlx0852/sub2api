package service

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// 账号用量查询的错误分类常量。
//
// 这些值原先定义在 antigravity_quota_fetcher.go 中（该平台已下线，
// openspec: remove-antigravity-platform），但 account_usage_service 的通用
// 错误处理路径仍在使用，因此保留为平台无关的共享常量。

const (
	forbiddenTypeValidation = "validation"
	forbiddenTypeViolation  = "violation"
	forbiddenTypeForbidden  = "forbidden"

	errorCodeForbidden       = "forbidden"
	errorCodeUnauthenticated = "unauthenticated"
	errorCodeRateLimited     = "rate_limited"
	errorCodeNetworkError    = "network_error"
)

// antigravityQuotaWindowDuration 把窗口标签（"5h"/"7d"/"1d" 等）归一为时长与标准标签。
// 原属 Antigravity 额度抓取，现被通用用量统计复用。
func antigravityQuotaWindowDuration(window, label string) (time.Duration, string) {
	value := strings.ToLower(strings.TrimSpace(window + " " + label))
	switch {
	case strings.Contains(value, "5h"), strings.Contains(value, "5 hour"), strings.Contains(value, "five hour"):
		return 5 * time.Hour, "5h"
	case strings.Contains(value, "7d"), strings.Contains(value, "week"):
		return 7 * 24 * time.Hour, "7d"
	case strings.Contains(value, "1d"), strings.Contains(value, "daily"), strings.Contains(value, "day"):
		return 24 * time.Hour, "1d"
	default:
		return 0, ""
	}
}

// classifyForbiddenType 根据 403 响应体判断禁止类型（验证/违规/其它）。
func classifyForbiddenType(body string) string {
	lower := strings.ToLower(body)
	switch {
	case strings.Contains(lower, "validation_required") ||
		strings.Contains(lower, "verify your account") ||
		strings.Contains(lower, "validation_url"):
		return forbiddenTypeValidation
	case strings.Contains(lower, "terms of service") ||
		strings.Contains(lower, "violation"):
		return forbiddenTypeViolation
	default:
		return forbiddenTypeForbidden
	}
}

// urlPattern 用于从 403 响应体中提取 URL（降级方案）。
var urlPattern = regexp.MustCompile(`https://[^\s"'\\]+`)

// extractValidationURL 从 403 响应 JSON 中提取验证/申诉链接。
func extractValidationURL(body string) string {
	var parsed struct {
		Error struct {
			Details []struct {
				Metadata map[string]string `json:"metadata"`
			} `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(body), &parsed) == nil {
		for _, detail := range parsed.Error.Details {
			if u := detail.Metadata["validation_url"]; u != "" {
				return u
			}
			if u := detail.Metadata["appeal_url"]; u != "" {
				return u
			}
		}
	}

	lower := strings.ToLower(body)
	if !strings.Contains(lower, "validation") &&
		!strings.Contains(lower, "verify") &&
		!strings.Contains(lower, "appeal") {
		return ""
	}
	normalized := strings.ReplaceAll(body, `\u0026`, "&")
	if m := urlPattern.FindString(normalized); m != "" {
		return m
	}
	return ""
}
