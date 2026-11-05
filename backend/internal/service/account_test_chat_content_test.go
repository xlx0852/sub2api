package service

import "testing"

// 回归：聚合上游（Mistral La Plateforme 上的 zai-glm-5-3）把 chat-completions 的
// content 发成块数组而不是字符串。旧代码用 content.(string) 断言，块数组被静默丢弃，
// 诊断因此报「未收到答案正文」，而模型其实答对了。网关真实转发不受影响（另有归一化），
// 只有诊断流解析在这里。
func TestChatCompletionContentTextHandlesBlockArrays(t *testing.T) {
	cases := []struct {
		name string
		msg  map[string]any
		want string
	}{
		{
			name: "plain string (OpenAI schema)",
			msg:  map[string]any{"content": "42"},
			want: "42",
		},
		{
			name: "empty string",
			msg:  map[string]any{"content": ""},
			want: "",
		},
		{
			name: "nil content",
			msg:  map[string]any{"content": nil},
			want: "",
		},
		{
			name: "missing content",
			msg:  map[string]any{"role": "assistant"},
			want: "",
		},
		{
			name: "aggregator block array: thinking then text",
			msg: map[string]any{"content": []any{
				map[string]any{
					"type":     "thinking",
					"thinking": []any{map[string]any{"type": "text", "text": "17 + 25 = 42"}},
					"closed":   true,
				},
				map[string]any{"type": "text", "text": "42"},
			}},
			want: "42",
		},
		{
			name: "thinking only must not be judged as an answer",
			msg: map[string]any{"content": []any{
				map[string]any{
					"type":     "thinking",
					"thinking": []any{map[string]any{"type": "text", "text": "the answer might be 42"}},
				},
			}},
			want: "",
		},
		{
			name: "single text block object",
			msg:  map[string]any{"content": map[string]any{"type": "text", "text": "55"}},
			want: "55",
		},
		{
			name: "multiple text blocks concatenate",
			msg: map[string]any{"content": []any{
				map[string]any{"type": "text", "text": "答"},
				map[string]any{"type": "text", "text": "案 55"},
			}},
			want: "答案 55",
		},
		{
			name: "tool call blocks ignored",
			msg: map[string]any{"content": []any{
				map[string]any{"type": "tool_use", "id": "x"},
				map[string]any{"type": "text", "text": "55"},
			}},
			want: "55",
		},
	}
	for _, testCase := range cases {
		if got := chatCompletionContentText(testCase.msg); got != testCase.want {
			t.Errorf("%s: got %q want %q", testCase.name, got, testCase.want)
		}
	}
}

// The diagnostic answer must be judged from the block-array form too, so the verdict line
// appears instead of "no answer text" for aggregator upstreams.
func TestJudgeReasoningProbeAcceptsBlockArrayAnswer(t *testing.T) {
	msg := map[string]any{"content": []any{
		map[string]any{"type": "thinking", "thinking": []any{map[string]any{"type": "text", "text": "63-8"}}},
		map[string]any{"type": "text", "text": "63-8=55"},
	}}
	answer := chatCompletionContentText(msg)
	if answer != "63-8=55" {
		t.Fatalf("extracted %q", answer)
	}
	verdict := judgeReasoningProbe(answer)
	if !verdict.Found || !verdict.Correct || verdict.Parsed != 55 {
		t.Fatalf("block-array answer not judged correctly: %+v", verdict)
	}
}
