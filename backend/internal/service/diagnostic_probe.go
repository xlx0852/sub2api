package service

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Reasoning degradation probe.
//
// Diagnostics used to send "hi", which proves transport but says nothing about whether the
// upstream still reasons like the model it claims to be. This probe sends one short,
// unambiguous reasoning problem with a single integer answer instead, and the runner records
// whether the answer matches. The expected value is kept here, server side only — it is never
// part of the prompt.
//
// The problem is deliberately simple (identify a sequence, then subtract), so that:
//   - a healthy model answers in a few tokens instead of burning the budget on thinking;
//   - a degraded model answering from pattern rather than arithmetic gives a recognisably
//     different number;
//   - there is no plausible wrong branch a competent model can legitimately reach. The
//     previous pigeonhole problem had one (derived answer 29 vs a widely reproduced 21), which
//     made every disagreement ambiguous between "upstream degraded" and "upstream answered the
//     other interpretation".
//
// Sequence 3, 7, 15, 31, ... is previous × 2 + 1, so the fifth term is 63; 63 − 8 = 55.
const reasoningProbeExpectedAnswer = 55

// reasoningProbePrompt is sent verbatim as the reasoning probe request body.
const reasoningProbePrompt = `按规律填空，只输出最终整数，不要解释：
数列：3, 7, 15, 31, ？
把问号处的数字减去 8，结果是多少？`

var (
	// Answers like "答案：55", "结果是 55", "结果：55", "answer is 55", "= 55".
	// 不含裸「是」：模型常复述数列（"数列是 3, 7, 15, 31…"），裸「是」会把 3 抓成答案。
	probeAnswerWithMarker = regexp.MustCompile(`(?i)(?:最终|结果|答案|得数|answer|result|total)\s*(?:为|是|:|：|=|is)?\s*\**\s*(\d{1,4})`)
	// Any standalone integer in the answer text.
	probeAnyInteger = regexp.MustCompile(`\d{1,4}`)
	probeCodeFence  = regexp.MustCompile("(?s)```[a-zA-Z]*\\n(.*?)```")
)

// probeVerdict is the outcome of judging one diagnostic answer.
type probeVerdict struct {
	// Parsed is the integer taken from the answer, when one could be read.
	Parsed int
	// Found reports whether any integer was parsed at all (false = refusal/empty/truncated).
	Found bool
	// Correct reports whether the parsed value matches the expected answer.
	Correct bool
}

// expectedProbeAnswer returns the configured answer key, falling back to the verified default.
func (s *AccountTestService) expectedProbeAnswer() int {
	if s != nil && s.cfg != nil && s.cfg.Diagnostics.ReasoningProbeExpectedAnswer > 0 {
		return s.cfg.Diagnostics.ReasoningProbeExpectedAnswer
	}
	return reasoningProbeExpectedAnswer
}

// judgeReasoningProbe extracts the model's final number and compares it with the expectation.
func judgeReasoningProbe(answer string) probeVerdict {
	return judgeReasoningProbeWith(answer, reasoningProbeExpectedAnswer)
}

// judgeReasoningProbeWith judges against an explicit answer key.
func judgeReasoningProbeWith(answer string, expected int) probeVerdict {
	text := strings.TrimSpace(answer)
	if text == "" {
		return probeVerdict{}
	}
	// Prefer the content of a fenced block (models often wrap the final number), then the LAST
	// "answer:" style marker (a model may restate the question before answering), then the last
	// standalone integer in the whole reply, which is where a normal answer sentence puts it.
	candidates := make([]string, 0, 4)
	if match := probeCodeFence.FindStringSubmatch(text); len(match) == 2 {
		candidates = append(candidates, match[1])
	}
	if matches := probeAnswerWithMarker.FindAllStringSubmatch(text, -1); len(matches) > 0 {
		last := matches[len(matches)-1]
		if len(last) == 2 {
			candidates = append(candidates, last[1])
		}
	}
	all := probeAnyInteger.FindAllString(text, -1)
	if len(all) > 0 {
		candidates = append(candidates, all[len(all)-1])
	}
	for _, candidate := range candidates {
		value, err := strconv.Atoi(strings.TrimSpace(candidate))
		if err != nil {
			continue
		}
		return probeVerdict{Parsed: value, Found: true, Correct: value == expected}
	}
	return probeVerdict{}
}

// isProbeStreamTimeout reports whether an error is only the probe running out of time rather
// than an upstream failure. The reasoning answer is far longer than a greeting, so a slow
// upstream can hit the test budget while still being perfectly healthy.
func isProbeStreamTimeout(errText string) bool {
	lowered := strings.ToLower(strings.TrimSpace(errText))
	if lowered == "" {
		return false
	}
	for _, marker := range []string{"context deadline exceeded", "context canceled", "timeout", "timed out", "stream read error"} {
		if strings.Contains(lowered, marker) {
			return true
		}
	}
	return false
}

// probeTruncatedVerdict marks an answer that was cut short, so the reader knows the probe could
// not judge this sample instead of reading it as a wrong answer.
func probeTruncatedVerdict() string {
	return "[降智检测] 上游在限定时间内未给完答案（已收到部分内容）→ 本样本未判定"
}

// probeNoAnswerVerdict marks a sample that produced no answer text at all. Such a sample must be
// labelled explicitly: an empty response otherwise reads exactly like a passing test.
// Two causes dominate and the operator needs both named: a reasoning model burning the whole
// max_tokens budget on thinking, and an upstream that answers 200 with only reasoning/empty
// content because it is out of capacity (observed: zai-glm-5-3 returning
// backend_out_of_capacity as a 200 stream with no message content).
func probeNoAnswerVerdict() string {
	return "[降智检测] 未收到答案正文 → 本样本未判定（常见原因：推理预算被 thinking 耗尽，或上游容量不足/限流；请复测或查该上游状态）"
}

// formatProbeVerdict renders the one-line report appended to a diagnostic answer, so both the
// diagnostics panel and the account usage drawer show the judgement without a schema change.
func formatProbeVerdict(verdict probeVerdict) string {
	return formatProbeVerdictWith(verdict, reasoningProbeExpectedAnswer)
}

func formatProbeVerdictWith(verdict probeVerdict, expected int) string {
	switch {
	case !verdict.Found:
		return "[降智检测] 未从回答中解析出整数（疑似拒答、截断或答非所问）"
	case verdict.Correct:
		return fmt.Sprintf("[降智检测] 期望 %d，模型给出 %d → 正确", expected, verdict.Parsed)
	default:
		// One wrong answer is a lead, not a verdict: the same upstream has been observed
		// answering differently on consecutive runs, so the report asks for repeat samples
		// instead of accusing.
		line := fmt.Sprintf("[降智检测] 期望 %d，模型给出 %d → 不正确（疑似降智，建议多次复测确认）",
			expected, verdict.Parsed)
		// If the configured key differs from the strictly derived answer and the model produced
		// that derived answer, say so instead of hiding the discrepancy behind the key.
		if expected != reasoningProbeExpectedAnswer && verdict.Parsed == reasoningProbeExpectedAnswer {
			line += fmt.Sprintf("（注：按题面严格推导应为 %d，当前判定键为 %d）",
				reasoningProbeExpectedAnswer, expected)
		}
		return line
	}
}
