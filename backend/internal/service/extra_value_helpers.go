package service

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// 从 accounts.extra / 配额原始 payload 中安全读取弱类型 JSON 值的共享辅助函数。
// 原先随 profit_service.go 存放，利润模块移除后仍被 account_quota_window 与
// openai_quota_service 使用，独立到本文件。

func asStringAnyMap(v any) map[string]any {
	if v == nil {
		return nil
	}
	switch m := v.(type) {
	case map[string]any:
		return m
	case map[string]string:
		out := make(map[string]any, len(m))
		for k, val := range m {
			out[k] = val
		}
		return out
	default:
		// Some DB drivers decode jsonb objects as map[any]any.
		if raw, ok := v.(map[any]any); ok {
			out := make(map[string]any, len(raw))
			for k, val := range raw {
				out[fmt.Sprint(k)] = val
			}
			return out
		}
		encoded, err := json.Marshal(v)
		if err == nil {
			var out map[string]any
			if json.Unmarshal(encoded, &out) == nil {
				return out
			}
		}
	}
	return nil
}

func firstNonNil(values ...any) any {
	for _, v := range values {
		if v == nil {
			continue
		}
		if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
			continue
		}
		return v
	}
	return nil
}

func anyToFloat64(v any) *float64 {
	if v == nil {
		return nil
	}
	switch n := v.(type) {
	case float64:
		return &n
	case float32:
		f := float64(n)
		return &f
	case int:
		f := float64(n)
		return &f
	case int32:
		f := float64(n)
		return &f
	case int64:
		f := float64(n)
		return &f
	case json.Number:
		if f, err := n.Float64(); err == nil {
			return &f
		}
	case string:
		s := strings.TrimSpace(n)
		if s == "" {
			return nil
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return &f
		}
	}
	return nil
}

func anyToTimeFlexible(v any) *time.Time {
	if v == nil {
		return nil
	}
	switch n := v.(type) {
	case time.Time:
		t := n.UTC()
		return &t
	case *time.Time:
		if n == nil {
			return nil
		}
		t := n.UTC()
		return &t
	case string:
		s := strings.TrimSpace(n)
		if s == "" {
			return nil
		}
		layouts := []string{
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02T15:04:05.999999999Z07:00",
			"2006-01-02 15:04:05.999999999Z07:00",
			"2006-01-02 15:04:05Z07:00",
		}
		for _, layout := range layouts {
			if ts, err := time.Parse(layout, s); err == nil {
				t := ts.UTC()
				return &t
			}
		}
		// Some payloads omit timezone; assume UTC.
		if ts, err := time.ParseInLocation("2006-01-02T15:04:05.999999999", s, time.UTC); err == nil {
			t := ts.UTC()
			return &t
		}
		if ts, err := time.ParseInLocation("2006-01-02T15:04:05", s, time.UTC); err == nil {
			t := ts.UTC()
			return &t
		}
	case float64:
		// unix seconds
		if n > 1e9 && n < 1e12 {
			tt := time.Unix(int64(n), 0).UTC()
			return &tt
		}
	case int64:
		if n > 1e9 && n < 1e12 {
			tt := time.Unix(n, 0).UTC()
			return &tt
		}
	}
	return nil
}

func extraTime(extra map[string]any, key string) *time.Time {
	if extra == nil {
		return nil
	}
	v, ok := extra[key]
	if !ok || v == nil {
		return nil
	}
	switch n := v.(type) {
	case string:
		s := strings.TrimSpace(n)
		if s == "" {
			return nil
		}
		if ts, err := time.Parse(time.RFC3339, s); err == nil {
			t := ts.UTC()
			return &t
		}
		if ts, err := time.Parse(time.RFC3339Nano, s); err == nil {
			t := ts.UTC()
			return &t
		}
	case time.Time:
		t := n.UTC()
		return &t
	case *time.Time:
		if n == nil {
			return nil
		}
		t := n.UTC()
		return &t
	}
	return nil
}

func extraInt(extra map[string]any, key string) *int {
	if extra == nil {
		return nil
	}
	v, ok := extra[key]
	if !ok || v == nil {
		return nil
	}
	switch n := v.(type) {
	case int:
		return &n
	case int32:
		i := int(n)
		return &i
	case int64:
		i := int(n)
		return &i
	case float64:
		i := int(n)
		return &i
	case float32:
		i := int(n)
		return &i
	}
	return nil
}

func anyToInt64(v any) *int64 {
	if v == nil {
		return nil
	}
	switch n := v.(type) {
	case int:
		i := int64(n)
		return &i
	case int32:
		i := int64(n)
		return &i
	case int64:
		return &n
	case float64:
		i := int64(n)
		return &i
	case float32:
		i := int64(n)
		return &i
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return &i
		}
	}
	return nil
}

func extraFloat(extra map[string]any, key string) *float64 {
	if extra == nil {
		return nil
	}
	v, ok := extra[key]
	if !ok || v == nil {
		return nil
	}
	switch n := v.(type) {
	case float64:
		return &n
	case float32:
		f := float64(n)
		return &f
	case int:
		f := float64(n)
		return &f
	case int64:
		f := float64(n)
		return &f
	}
	return nil
}

// isSubscriptionAccountType 判断账号类型是否为订阅制账号（OAuth / Setup Token）。
func isSubscriptionAccountType(accountType string) bool {
	return accountType == AccountTypeOAuth || accountType == AccountTypeSetupToken
}

// classifyQuotaWindow 将上游窗口分钟数归类为 5h / 24h / 7d / 30d 等标准窗口。
func classifyQuotaWindow(defaultKind string, minutes int) (kind, label string) {
	label = formatQuotaWindowLabel(minutes)
	if minutes <= 0 {
		return defaultKind, defaultKind
	}
	switch {
	case almostQuotaMinutes(minutes, 300):
		return "5h", label
	case almostQuotaMinutes(minutes, 1440):
		return "24h", label
	case almostQuotaMinutes(minutes, 10080):
		return "7d", label
	case minutes >= 20*24*60: // ≥20 天视作月度滚动窗
		return "30d", label
	case minutes >= 6*24*60 && minutes <= 10*24*60:
		return "7d", label
	default:
		if defaultKind != "" {
			return defaultKind, label
		}
		return "other", label
	}
}

func formatQuotaWindowLabel(minutes int) string {
	if minutes <= 0 {
		return "window"
	}
	if minutes < 90 {
		return fmt.Sprintf("%dm", minutes)
	}
	if minutes < 36*60 {
		h := float64(minutes) / 60.0
		if almostEqualFloat(h, math.Round(h), 0.05) {
			return fmt.Sprintf("%dh", int(math.Round(h)))
		}
		return fmt.Sprintf("%.1fh", h)
	}
	days := float64(minutes) / (24.0 * 60.0)
	if almostEqualFloat(days, math.Round(days), 0.05) {
		return fmt.Sprintf("%dd", int(math.Round(days)))
	}
	return fmt.Sprintf("%.1fd", days)
}

func almostQuotaMinutes(got, want int) bool {
	if want <= 0 {
		return false
	}
	delta := got - want
	if delta < 0 {
		delta = -delta
	}
	// 允许约 5% 偏差（上游窗口偶发非整）
	return delta*20 <= want
}

func almostEqualFloat(a, b, eps float64) bool {
	if a > b {
		return a-b <= eps
	}
	return b-a <= eps
}
