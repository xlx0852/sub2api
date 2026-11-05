package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
)

func TestReasoningProbePromptNeverLeaksTheAnswer(t *testing.T) {
	// The whole point is that the model has to work it out; leaking the answer (or the
	// intermediate sequence term) would invalidate the probe.
	for _, leak := range []string{"55", "63"} {
		if strings.Contains(reasoningProbePrompt, leak) {
			t.Errorf("prompt contains %q, which gives the answer or its last step away", leak)
		}
	}
	if !strings.Contains(reasoningProbePrompt, "3, 7, 15, 31") {
		t.Error("prompt lost the sequence")
	}
}

func TestReasoningProbeExpectedAnswerIsTheVerifiedValue(t *testing.T) {
	// Sequence 3, 7, 15, 31 is previous×2+1, so the fifth term is 63; 63 − 8 = 55.
	// The key stays a plain integer with a single derivable value, so a disagreement means the
	// upstream did not compute rather than "it picked the other interpretation".
	if reasoningProbeExpectedAnswer != 55 {
		t.Fatalf("expected answer changed to %d; redo the derivation before trusting the probe", reasoningProbeExpectedAnswer)
	}
	// The prompt must have exactly one answer to give: one blank in the sequence and one
	// subtraction, both spelled out, so a wrong answer means the upstream did not compute
	// rather than "it read the question differently".
	if strings.Count(reasoningProbePrompt, "？") != 2 {
		t.Errorf("prompt should ask the sequence blank and the subtraction, got %d questions",
			strings.Count(reasoningProbePrompt, "？"))
	}
	if !strings.Contains(reasoningProbePrompt, "减去 8") {
		t.Error("prompt lost the explicit operation that makes the answer unambiguous")
	}
}

func TestJudgeReasoningProbeParsesRealAnswerShapes(t *testing.T) {
	cases := []struct {
		name      string
		answer    string
		wantFound bool
		wantValue int
		wantOK    bool
	}{
		{"plain integer", "55", true, 55, true},
		{"chinese sentence", "结果是 55。", true, 55, true},
		{"marker with colon", "答案：55", true, 55, true},
		{"english", "The result is 55.", true, 55, true},
		{"fenced block", "```\n55\n```", true, 55, true},
		{"bold", "**55**", true, 55, true},
		{"wrong answer: forgot to subtract", "63", true, 63, false},
		{"wrong answer: wrong rule", "47", true, 47, false},
		{"reasoning then answer", "差值是 8，因此答案是 55。", true, 55, true},
		{"restates the sequence then answers", "3, 7, 15, 31, 63，减去 8 等于 55。", true, 55, true},
		{"refusal", "抱歉，我无法回答这个问题。", false, 0, false},
		{"empty", "   ", false, 0, false},
	}
	for _, testCase := range cases {
		got := judgeReasoningProbe(testCase.answer)
		if got.Found != testCase.wantFound {
			t.Errorf("%s: found=%v want %v (%q)", testCase.name, got.Found, testCase.wantFound, testCase.answer)
			continue
		}
		if testCase.wantFound {
			if got.Parsed != testCase.wantValue {
				t.Errorf("%s: parsed %d want %d (%q)", testCase.name, got.Parsed, testCase.wantValue, testCase.answer)
			}
			if got.Correct != testCase.wantOK {
				t.Errorf("%s: correct=%v want %v (%q)", testCase.name, got.Correct, testCase.wantOK, testCase.answer)
			}
		}
	}
}

func TestDiagnosticPayloadsUseTheProbe(t *testing.T) {
	chat := createOpenAIChatCompletionsTestPayload("gpt-5.5", "")
	messages, _ := chat["messages"].([]map[string]any)
	if len(messages) != 1 || messages[0]["content"] != reasoningProbePrompt {
		t.Errorf("chat completions default prompt is not the probe: %+v", chat)
	}

	responses := createOpenAIDiagnosticPayload("gpt-5.5", true)
	if !strings.Contains(stringifyPayload(t, responses), "3, 7, 15, 31") {
		t.Errorf("responses diagnostic payload is not the probe: %+v", responses)
	}

	// The usage/quota probe must stay cheap.
	usage := createOpenAITestPayload("gpt-5.5", true)
	if strings.Contains(stringifyPayload(t, usage), "3, 7, 15, 31") {
		t.Error("usage probe must keep the trivial prompt")
	}
}

func stringifyPayload(t *testing.T, payload map[string]any) string {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return string(encoded)
}

func TestEmitReasoningProbeVerdictAppendsJudgement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &AccountTestService{}

	render := func(body string) string {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
		service.emitReasoningProbeVerdict(c, body)
		return recorder.Body.String()
	}

	out := render("data: {\"type\":\"content\",\"text\":\"答案是 63\"}\n")
	if !strings.Contains(out, "降智检测") || !strings.Contains(out, "不正确") {
		t.Fatalf("verdict not appended for a wrong answer: %q", out)
	}

	if got := render("data: {\"type\":\"content\",\"text\":\"data:image/png;base64,AAA\"}\n"); strings.Contains(got, "降智检测") {
		t.Fatalf("image answers must not be judged: %q", got)
	}

	if got := render("data: {\"type\":\"error\",\"error\":\"boom\"}\n"); strings.Contains(got, "降智检测") {
		t.Fatalf("failed tests must not be judged: %q", got)
	}
}

func TestDiagnosticVerdictIsRecordedExactlyOnce(t *testing.T) {
	// The SSE wrapper appends the verdict; the background runner must not annotate again, or the
	// diagnostics history shows the judgement twice (this happened in production).
	body := "data: {\"type\":\"content\",\"text\":\"55\"}\n" +
		"data: {\"type\":\"content\",\"text\":\"\\n" + formatProbeVerdict(judgeReasoningProbe("55")) + "\"}\n"
	responseText, errMsg := parseTestSSEOutput(body)
	if errMsg != "" {
		t.Fatalf("unexpected error: %s", errMsg)
	}
	if got := strings.Count(responseText, "[降智检测]"); got != 1 {
		t.Fatalf("verdict recorded %d times, want 1: %q", got, responseText)
	}
	if _, errMsg := parseTestSSEOutput(body); errMsg != "" {
		t.Fatal(errMsg)
	}
	// The source of the runner must not re-annotate the parsed text.
	source, err := os.ReadFile("account_test_service.go")
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	if strings.Contains(string(source), "annotateDiagnosticAnswer") {
		t.Error("background runner still annotates; the verdict would be duplicated")
	}
}

func TestProbeAnswerKeyIsConfigurable(t *testing.T) {
	// The answer key can be overridden by configuration (env DIAGNOSTICS_REASONING_PROBE_EXPECTED_ANSWER)
	// so an operator is not blocked on a rebuild. The default stays the derived value, and the
	// report always states which key was used, so a wrong key is visible rather than silent.
	if got := (&AccountTestService{}).expectedProbeAnswer(); got != 55 {
		t.Fatalf("default key = %d, want the derived 55", got)
	}
	configured := &AccountTestService{cfg: &config.Config{Diagnostics: config.DiagnosticsConfig{ReasoningProbeExpectedAnswer: 63}}}
	if got := configured.expectedProbeAnswer(); got != 63 {
		t.Fatalf("configured key = %d, want 63", got)
	}

	verdict := judgeReasoningProbeWith("63", 63)
	if !verdict.Correct {
		t.Error("with a 63 key, a 63 answer must count as correct")
	}
	line := formatProbeVerdictWith(verdict, 63)
	if !strings.Contains(line, "期望 63") || !strings.Contains(line, "正确") {
		t.Errorf("report must name the key actually used: %q", line)
	}
	// Sanity: the same answer against the derived key is wrong, which is exactly why the key matters.
	wrong := judgeReasoningProbeWith("63", 55)
	if wrong.Correct {
		t.Error("63 must not count as correct against the derived key")
	}
}

func TestProbeTimeoutWithPartialContentIsNotAFailure(t *testing.T) {
	// Regression: the reasoning answer is slow, and a slow upstream used to turn the whole
	// diagnostics run into "failed" (feeding quota-wall/demote logic and dropping the
	// availability rate). Partial content proves the account answers.
	cases := []struct {
		err  string
		want bool
	}{
		{"Chat Completions stream read error from /v1/chat/completions: context deadline exceeded", true},
		{"context canceled", true},
		{"API returned 401: invalid_api_key", false},
		{"上游返回 403: INSUFFICIENT_BALANCE", false},
		{"", false},
	}
	for _, testCase := range cases {
		if got := isProbeStreamTimeout(testCase.err); got != testCase.want {
			t.Errorf("isProbeStreamTimeout(%q) = %v, want %v", testCase.err, got, testCase.want)
		}
	}
	if !strings.Contains(probeTruncatedVerdict(), "未判定") {
		t.Error("truncated answers must be reported as unjudged, not wrong")
	}
}

func TestProbePromptAsksForABriefAnswer(t *testing.T) {
	// Latency is the probe's main cost; the prompt must ask for a short answer.
	if !strings.Contains(reasoningProbePrompt, "不要解释") {
		t.Error("prompt no longer asks for a brief answer, which raises diagnostics latency")
	}
}

func TestConfiguredKeyDoesNotHideTheStrictAnswer(t *testing.T) {
	// The operator may set their own answer key. When it differs from the derived value and the
	// model produced that value, the report must say so rather than silently calling a correct
	// derivation wrong.
	line := formatProbeVerdictWith(judgeReasoningProbeWith("55", 63), 63)
	if !strings.Contains(line, "期望 63") || !strings.Contains(line, "模型给出 55") {
		t.Errorf("report must state the configured key and the observed answer: %q", line)
	}
	if !strings.Contains(line, "严格推导应为 55") {
		t.Errorf("report must disclose the strict derivation: %q", line)
	}
	// With the default key the note is unnecessary noise and must not appear.
	if got := formatProbeVerdictWith(judgeReasoningProbeWith("55", 55), 55); strings.Contains(got, "严格推导") {
		t.Errorf("unexpected note with the default key: %q", got)
	}
}
