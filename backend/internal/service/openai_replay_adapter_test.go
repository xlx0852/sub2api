package service

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestNormalizeOpenAIRejectedReplayPairByCallIDRefusesTrueOrphan(t *testing.T) {
	t.Parallel()

	body := []byte(`{"input":[{"type":"custom_tool_call_output","call_id":"fc_orphan","output":"Done"}]}`)
	retryBody, changed, err := normalizeOpenAIRejectedReplayPairByCallID(body, "fc_orphan")

	require.NoError(t, err)
	require.False(t, changed)
	require.Nil(t, retryBody)
}

func TestNormalizeOpenAIRejectedReplayPairByCallIDOnlyChangesMatchingPair(t *testing.T) {
	t.Parallel()

	body := []byte(`{"input":[
		{"type":"function_call","call_id":"fc_target","name":"patch","arguments":"{}"},
		{"type":"custom_tool_call_output","call_id":"fc_target","output":"Done"},
		{"type":"custom_tool_call","call_id":"call_keep","name":"search","input":"q"},
		{"type":"custom_tool_call_output","call_id":"call_keep","output":"keep"}
	]}`)
	retryBody, changed, err := normalizeOpenAIRejectedReplayPairByCallID(body, "fc_target")

	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "function_call", gjson.GetBytes(retryBody, "input.0.type").String())
	require.Equal(t, "function_call_output", gjson.GetBytes(retryBody, "input.1.type").String())
	require.Equal(t, "custom_tool_call", gjson.GetBytes(retryBody, "input.2.type").String())
	require.Equal(t, "custom_tool_call_output", gjson.GetBytes(retryBody, "input.3.type").String())
}

func TestNormalizeOpenAIRejectedReplayPairByCallIDResolvesUniqueItemIDAlias(t *testing.T) {
	t.Parallel()

	body := []byte(`{"input":[
		{"type":"function_call","id":"fc_alias","call_id":"call_real","name":"patch","arguments":"{}"},
		{"type":"custom_tool_call_output","call_id":"fc_alias","output":"Done"}
	]}`)
	retryBody, changed, err := normalizeOpenAIRejectedReplayPairByCallID(body, "fc_alias")

	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "function_call", gjson.GetBytes(retryBody, "input.0.type").String())
	require.Equal(t, "function_call_output", gjson.GetBytes(retryBody, "input.1.type").String())
	require.Equal(t, "call_real", gjson.GetBytes(retryBody, "input.1.call_id").String())
}

func TestNormalizeOpenAIRejectedReplayPairByCallIDResolvesCallToFCPrefixAlias(t *testing.T) {
	t.Parallel()

	body := []byte(`{"input":[
		{"type":"custom_tool_call","id":"ctc_1","call_id":"call_wJfEmRwT5FY7GEbWbYh5K7vq","name":"exec","input":"go test"},
		{"type":"custom_tool_call_output","id":"ctco_1","call_id":"call_wJfEmRwT5FY7GEbWbYh5K7vq","output":"ok"}
	]}`)
	retryBody, changed, err := normalizeOpenAIRejectedReplayPairByCallID(body, "fc_wJfEmRwT5FY7GEbWbYh5K7vq")

	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "function_call", gjson.GetBytes(retryBody, "input.0.type").String())
	require.Equal(t, "function_call_output", gjson.GetBytes(retryBody, "input.1.type").String())
	require.Equal(t, "fc_wJfEmRwT5FY7GEbWbYh5K7vq", gjson.GetBytes(retryBody, "input.0.call_id").String())
	require.Equal(t, "fc_wJfEmRwT5FY7GEbWbYh5K7vq", gjson.GetBytes(retryBody, "input.1.call_id").String())
}

// Real session shape for fc_bKQeo...: client still holds call_* on both sides,
// while the upstream rejection message already rewrote the association key to
// fc_*. Repair must rewrite both items even though neither side is exact-match
// on the error call_id until prefix alias resolution.
func TestNormalizeOpenAIRejectedReplayPairByCallIDRepairsSessionShapeCallBPrefix(t *testing.T) {
	t.Parallel()

	body := []byte(`{"input":[
		{"type":"custom_tool_call","id":"ctc_03ba88029cd0a4ab016a7337381ffc819989120c6843421dc3","call_id":"call_bKQeoEfitPNuvbVgV3DsQMuw","name":"exec","input":"ssh sub2api-prod"},
		{"type":"custom_tool_call_output","id":"ctco_019fd20f-becb-7e22-b7b3-d63f3f82065a","call_id":"call_bKQeoEfitPNuvbVgV3DsQMuw","output":"PUBLIC=0.1.209"}
	]}`)
	retryBody, changed, err := normalizeOpenAIRejectedReplayPairByCallID(body, "fc_bKQeoEfitPNuvbVgV3DsQMuw")

	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "function_call", gjson.GetBytes(retryBody, "input.0.type").String())
	require.Equal(t, "function_call_output", gjson.GetBytes(retryBody, "input.1.type").String())
	require.Equal(t, "fc_bKQeoEfitPNuvbVgV3DsQMuw", gjson.GetBytes(retryBody, "input.0.call_id").String())
	require.Equal(t, "fc_bKQeoEfitPNuvbVgV3DsQMuw", gjson.GetBytes(retryBody, "input.1.call_id").String())
}

// Mixed pair: server-collected replay function_call already uses fc_*, while the
// client delta still emits custom_tool_call_output with call_*. Direct call match
// plus prefix-equivalent output must both land on the error-reported call_id.
func TestNormalizeOpenAIRejectedReplayPairByCallIDRepairsDirectCallWithPrefixOutput(t *testing.T) {
	t.Parallel()

	body := []byte(`{"input":[
		{"type":"function_call","call_id":"fc_bKQeoEfitPNuvbVgV3DsQMuw","name":"exec","arguments":"{\"input\":\"ssh\"}"},
		{"type":"custom_tool_call_output","call_id":"call_bKQeoEfitPNuvbVgV3DsQMuw","output":"ok"}
	]}`)
	retryBody, changed, err := normalizeOpenAIRejectedReplayPairByCallID(body, "fc_bKQeoEfitPNuvbVgV3DsQMuw")

	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "function_call", gjson.GetBytes(retryBody, "input.0.type").String())
	require.Equal(t, "function_call_output", gjson.GetBytes(retryBody, "input.1.type").String())
	require.Equal(t, "fc_bKQeoEfitPNuvbVgV3DsQMuw", gjson.GetBytes(retryBody, "input.0.call_id").String())
	require.Equal(t, "fc_bKQeoEfitPNuvbVgV3DsQMuw", gjson.GetBytes(retryBody, "input.1.call_id").String())
}

func TestNormalizeOpenAIRejectedReplayPairByCallIDRefusesAmbiguousPrefixAlias(t *testing.T) {
	t.Parallel()

	body := []byte(`{"input":[
		{"type":"custom_tool_call","call_id":"call_same","name":"one","input":"x"},
		{"type":"custom_tool_call","call_id":"call_same","name":"two","input":"y"},
		{"type":"custom_tool_call_output","call_id":"call_same","output":"ok"}
	]}`)
	retryBody, changed, err := normalizeOpenAIRejectedReplayPairByCallID(body, "fc_same")

	require.NoError(t, err)
	require.False(t, changed)
	require.Nil(t, retryBody)
}

func TestNormalizeOpenAIRejectedReplayPairByCallIDPrefersDirectCallIDOverAlias(t *testing.T) {
	t.Parallel()

	body := []byte(`{"input":[
		{"type":"function_call","id":"fc_other","call_id":"fc_target","name":"direct","arguments":"{}"},
		{"type":"function_call","id":"fc_target","call_id":"call_alias","name":"alias","arguments":"{}"},
		{"type":"custom_tool_call_output","call_id":"fc_target","output":"Done"}
	]}`)
	retryBody, changed, err := normalizeOpenAIRejectedReplayPairByCallID(body, "fc_target")

	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "function_call_output", gjson.GetBytes(retryBody, "input.2.type").String())
	require.Equal(t, "fc_target", gjson.GetBytes(retryBody, "input.2.call_id").String())
}

func TestNormalizeOpenAIRejectedReplayPairAtIndexOnlyChangesCallLinkedItems(t *testing.T) {
	t.Parallel()

	body := []byte(`{"model":"gpt-5.5","input":[
		{"type":"message","role":"user","content":"keep"},
		{"type":"custom_tool_call","id":"ctc_1","call_id":"call_1","name":"patch","input":"x"},
		{"type":"custom_tool_call_output","id":"ctco_1","call_id":"call_1","output":"ok"},
		{"type":"tool_search_call","id":"tsc_2","call_id":"call_2","name":"search","arguments":"{\"q\":\"keep\"}"}
	]}`)
	retryBody, changed, err := normalizeOpenAIRejectedReplayPairAtIndex(body, 1)

	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "keep", gjson.GetBytes(retryBody, "input.0.content").String())
	require.Equal(t, "function_call", gjson.GetBytes(retryBody, "input.1.type").String())
	require.Equal(t, "function_call_output", gjson.GetBytes(retryBody, "input.2.type").String())
	require.Equal(t, "tool_search_call", gjson.GetBytes(retryBody, "input.3.type").String())
	require.Equal(t, "call_2", gjson.GetBytes(retryBody, "input.3.call_id").String())
}

func TestNormalizeOpenAIRejectedReplayPairAtOutputWithoutCallID(t *testing.T) {
	t.Parallel()

	body := []byte(`{"model":"gpt-5.5","input":[
		{"type":"local_shell_call","id":"lc_shared","call_id":"call_1","name":"shell","action":{"command":["pwd"]}},
		{"type":"local_shell_call_output","id":"ctco_shared","output":"ok"},
		{"type":"message","role":"user","content":"keep"}
	]}`)
	retryBody, changed, err := normalizeOpenAIRejectedReplayPairAtIndex(body, 1)

	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "function_call", gjson.GetBytes(retryBody, "input.0.type").String())
	require.Equal(t, "call_1", gjson.GetBytes(retryBody, "input.0.call_id").String())
	require.Equal(t, "function_call_output", gjson.GetBytes(retryBody, "input.1.type").String())
	require.Equal(t, "call_1", gjson.GetBytes(retryBody, "input.1.call_id").String())
	require.Equal(t, "message", gjson.GetBytes(retryBody, "input.2.type").String())
}

func TestNormalizeOpenAIRejectedReplayPairAtIndexRejectsAmbiguousIdentity(t *testing.T) {
	t.Parallel()

	body := []byte(`{"input":[
		{"type":"custom_tool_call","id":"ctc_shared","call_id":"call_1","name":"patch","input":"x"},
		{"type":"custom_tool_call","id":"ctc_shared","call_id":"call_2","name":"patch","input":"y"},
		{"type":"custom_tool_call_output","id":"ctco_shared","output":"ok"}
	]}`)
	retryBody, changed, err := normalizeOpenAIRejectedReplayPairAtIndex(body, 2)

	require.NoError(t, err)
	require.False(t, changed)
	require.Nil(t, retryBody)
}

func FuzzNormalizeOpenAIRejectedReplayPairAtIndexNoPanic(f *testing.F) {
	f.Add(`{"input":[{"type":"custom_tool_call","call_id":"call_1","name":"patch","input":"x"}]}`, 0)
	f.Add(`{"input":[]}`, 109)
	f.Add(`not-json`, 0)

	f.Fuzz(func(t *testing.T, body string, index int) {
		retryBody, changed, err := normalizeOpenAIRejectedReplayPairAtIndex([]byte(body), index)
		if err == nil && changed {
			require.True(t, json.Valid(retryBody))
		}
	})
}
