package service

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestResponsesReplayItemIDLengthBoundary(t *testing.T) {
	for _, typ := range []string{"message", "reasoning", "compaction_summary", "function_call", "function_call_output", "custom_tool_call", "custom_tool_call_output", "mcp_tool_call", "mcp_tool_call_output", "tool_search_output"} {
		for _, size := range []int{0, 63, 64, 65, 83} {
			t.Run(fmt.Sprintf("%s/%d", typ, size), func(t *testing.T) {
				require.Equal(t, size > 64, hasOverlongOpenAIResponsesReplayItemID(typ, strings.Repeat("x", size)))
			})
		}
	}
	for _, typ := range []string{"item_reference", "unknown", "computer_call"} {
		require.False(t, hasOverlongOpenAIResponsesReplayItemID(typ, strings.Repeat("x", 83)))
	}
	// The upstream limit is characters, not UTF-8 bytes.
	require.False(t, hasOverlongOpenAIResponsesReplayItemID("message", strings.Repeat("界", 64)))
	require.True(t, hasOverlongOpenAIResponsesReplayItemID("message", strings.Repeat("界", 65)))
}

func TestResponsesReplayItemIDLength_PreservesReferencesAndPayload(t *testing.T) {
	longID := "fc_" + strings.Repeat("a", 80)
	body := []byte(`{"previous_response_id":"resp_keep","input":[{"type":"item_reference","id":"` + longID + `"},{"type":"function_call","id":"fc_` + strings.Repeat("b", 61) + `","call_id":"call_keep","arguments":"{}"},{"type":"reasoning","id":"rs_` + strings.Repeat("c", 80) + `","encrypted_content":"synthetic_encrypted_context","summary":[]},{"type":"future_item","id":"` + longID + `","data":{"id":"` + longID + `"}}]}`)
	next, changed, err := stripOverlongOpenAIResponsesInputItemIDs(body)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "resp_keep", gjson.GetBytes(next, "previous_response_id").String())
	require.Equal(t, longID, gjson.GetBytes(next, "input.0.id").String())
	require.Len(t, gjson.GetBytes(next, "input.1.id").String(), 64)
	require.False(t, gjson.GetBytes(next, "input.2.id").Exists())
	require.Equal(t, "synthetic_encrypted_context", gjson.GetBytes(next, "input.2.encrypted_content").String())
	require.Equal(t, longID, gjson.GetBytes(next, "input.3.id").String())
	require.Equal(t, longID, gjson.GetBytes(next, "input.3.data.id").String())
	again, changed, err := stripOverlongOpenAIResponsesInputItemIDs(next)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, next, again)
}

func TestResponsesReplayItemIDLength_MapCopyOnWrite(t *testing.T) {
	longID := "fc_" + strings.Repeat("x", 80)
	item := map[string]any{"type": "function_call", "id": longID, "call_id": "call_keep", "arguments": "{}"}
	input := []any{item}
	body := map[string]any{"input": input}
	require.True(t, stripOverlongOpenAIResponsesInputItemIDsInMap(body))
	require.Equal(t, longID, item["id"])
	require.Same(t, &input[0], &input[0])
	require.NotContains(t, body["input"].([]any)[0], "id")
	require.Equal(t, "call_keep", body["input"].([]any)[0].(map[string]any)["call_id"])
	require.False(t, stripOverlongOpenAIResponsesInputItemIDsInMap(body))
}
