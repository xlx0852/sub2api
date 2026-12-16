//go:build unit

package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestClampOpenAIResponsesCallID_ShortUnchanged(t *testing.T) {
	require.Equal(t, "fc_abc123", clampOpenAIResponsesCallID("fc_abc123"))
	require.Equal(t, "call_1", clampOpenAIResponsesCallID("call_1"))
	require.Equal(t, "", clampOpenAIResponsesCallID(""))
}

func TestClampOpenAIResponsesCallID_LongDeterministicAndWithinLimit(t *testing.T) {
	// 67-char id mirrors the production upstream rejection.
	longID := "call_" + strings.Repeat("a", 62)
	require.Equal(t, 67, len(longID))

	clamped := clampOpenAIResponsesCallID(longID)
	require.LessOrEqual(t, len(clamped), openAIResponsesCallIDMaxLen)
	require.True(t, strings.HasPrefix(clamped, "call_"))
	// same input must always map to same output so call/output pairing holds
	require.Equal(t, clamped, clampOpenAIResponsesCallID(longID))

	// different long ids should not collide after clamp
	other := "call_" + strings.Repeat("b", 62)
	require.NotEqual(t, clamped, clampOpenAIResponsesCallID(other))
}

func TestClampOpenAIResponsesCallIDsInBody(t *testing.T) {
	longID := "fc_" + strings.Repeat("q", 64)
	body := []byte(`{"model":"gpt-5.5","input":[{"type":"function_call","call_id":"` + longID + `","name":"bash","arguments":"{}"},{"type":"function_call_output","call_id":"` + longID + `","output":"ok"},{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}]}`)

	next, changed, err := clampOpenAIResponsesCallIDsInBody(body)
	require.NoError(t, err)
	require.True(t, changed)

	c0 := gjson.GetBytes(next, "input.0.call_id").String()
	c1 := gjson.GetBytes(next, "input.1.call_id").String()
	require.Equal(t, c0, c1)
	require.LessOrEqual(t, len(c0), openAIResponsesCallIDMaxLen)
	require.NotEqual(t, longID, c0)
	// non-tool items untouched
	require.Equal(t, "message", gjson.GetBytes(next, "input.2.type").String())
}
