//go:build unit

package service

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// /responses 不再提供 image_generation 工具生图能力：Grok 任意模型一律剥离。
func TestPatchGrokResponsesBodyStripsImageGeneration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		model string
	}{
		{name: "missing model", model: ""},
		{name: "grok-4.5", model: "grok-4.5"},
		{name: "grok-4.20", model: "grok-4.20-0309-reasoning"},
		{name: "grok-4.6", model: "grok-4.6"},
		{name: "grok-4.7", model: "grok-4.7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := []byte("{\"model\":\"" + tt.model + "\",\"input\":\"draw\",\"tools\":[{\"type\":\"image_generation\",\"action\":\"generate\"},{\"type\":\"web_search\"}]}")
			patched, err := patchGrokResponsesBody(body, tt.model)
			require.NoError(t, err)
			require.True(t, json.Valid(patched))
			require.True(t, gjson.GetBytes(patched, "tools.#(type==\"web_search\")").Exists())
			require.False(t, gjson.GetBytes(patched, "tools.#(type==\"image_generation\")").Exists())
		})
	}
}

func TestPatchGrokResponsesBodyDropsOrphanedImageGenerationChoice(t *testing.T) {
	t.Parallel()

	body := []byte("{\"model\":\"grok-4.6\",\"input\":\"draw a cat\",\"tools\":[{\"type\":\"image_generation\"},{\"type\":\"web_search\"}],\"tool_choice\":{\"type\":\"image_generation\"}}")
	patched, err := patchGrokResponsesBody(body, "grok-4.6")
	require.NoError(t, err)
	require.True(t, json.Valid(patched))
	require.True(t, gjson.GetBytes(patched, "tools.#(type==\"web_search\")").Exists())
	require.False(t, gjson.GetBytes(patched, "tools.#(type==\"image_generation\")").Exists())
	require.False(t, gjson.GetBytes(patched, "tool_choice").Exists())
}

func TestPatchGrokResponsesBodyStripsImageOnlyAllowedToolsChoice(t *testing.T) {
	t.Parallel()

	body := []byte("{\"model\":\"grok-4.6\",\"input\":\"draw a cat\",\"tools\":[{\"type\":\"image_generation\"},{\"type\":\"web_search\"}],\"tool_choice\":{\"type\":\"allowed_tools\",\"mode\":\"required\",\"tools\":[{\"type\":\"image_generation\"}]}}")
	patched, err := patchGrokResponsesBody(body, "grok-4.6")
	require.NoError(t, err)
	require.True(t, json.Valid(patched))
	require.True(t, gjson.GetBytes(patched, "tools.#(type==\"web_search\")").Exists())
	require.False(t, gjson.GetBytes(patched, "tools.#(type==\"image_generation\")").Exists())
}
