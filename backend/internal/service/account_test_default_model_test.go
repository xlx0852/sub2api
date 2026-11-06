package service

import "testing"

// 回归：未指定探针模型时优先用账号自己 mapping 里的模型。
//
// 组 34 的三个第三方网关账号只映射 glm-5.3 / kimi-k3 这类模型；用全局默认 gpt-5.5 探测会
// 得到 model_not_found，让人误判账号不可用（切换平台到 openai 后集中暴露）。
func TestFirstMappedModelIDPicksDeterministicEntry(t *testing.T) {
	account := &Account{Credentials: map[string]any{
		"model_mapping": map[string]any{
			"qwen3.8-max": "qwen3.8-max",
			"glm-5.3":     "glm-5.3",
			"kimi-k3":     "kimi-k3",
		},
	}}
	// 按名称排序取第一个：glm-5.3。
	if got := firstMappedModelID(account); got != "glm-5.3" {
		t.Fatalf("firstMappedModelID = %q, want glm-5.3", got)
	}
	// 同一输入重复调用必须稳定（map 遍历顺序随机，函数内部须自行排序）。
	for i := 0; i < 20; i++ {
		if got := firstMappedModelID(account); got != "glm-5.3" {
			t.Fatalf("unstable result on call %d: %q", i, got)
		}
	}
}

func TestFirstMappedModelIDEmptyCases(t *testing.T) {
	cases := []struct {
		name    string
		account *Account
	}{
		{"nil account", nil},
		{"no credentials", &Account{}},
		{"empty mapping", &Account{Credentials: map[string]any{"model_mapping": map[string]any{}}}},
		{"blank keys only", &Account{Credentials: map[string]any{"model_mapping": map[string]any{"  ": "x"}}}},
	}
	for _, tc := range cases {
		if got := firstMappedModelID(tc.account); got != "" {
			t.Errorf("%s: got %q, want empty", tc.name, got)
		}
	}
}
