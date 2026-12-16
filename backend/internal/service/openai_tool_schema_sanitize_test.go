package service

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestSanitizeOpenAIResponsesToolSchemasStripsStrictCompilerKeys(t *testing.T) {
	t.Parallel()

	body := []byte(`{
		"model":"gpt-6.3-astra",
		"input":[
			{"type":"message","role":"user","content":"hi"},
			{"type":"additional_tools","tools":[
				{"type":"function","name":"ls","parameters":{
					"type":"object",
					"properties":{
						"patterns":{"type":"array","items":{"type":"string"},"uniqueItems":true},
						"conditional":{"type":"object","if":{"required":["a"]},"then":{"required":["b"]},"else":{"required":["c"]},"patternProperties":{"^x-":{}}}
					},
					"required":["patterns"]
				}},
				{"type":"function","name":"nested","parameters":{
					"type":"object",
					"properties":{
						"case":{"oneOf":[
							{"type":"object","properties":{"a":{"type":"array","uniqueItems":true}}}
						]}
					}
				}}
			]}
		],
		"tools":[
			{"type":"function","name":"top","parameters":{
				"type":"object",
				"properties":{"ids":{"type":"array","items":{"type":"string"},"uniqueItems":true}}
			}}
		]
	}`)

	got, changed, err := sanitizeOpenAIResponsesToolSchemas(body)
	require.NoError(t, err)
	require.True(t, changed)

	require.False(t, gjson.GetBytes(got, `tools.0.parameters.properties.ids.uniqueItems`).Exists())
	require.False(t, gjson.GetBytes(got, `input.1.tools.0.parameters.properties.patterns.uniqueItems`).Exists())
	require.False(t, gjson.GetBytes(got, `input.1.tools.0.parameters.properties.conditional.if`).Exists())
	require.False(t, gjson.GetBytes(got, `input.1.tools.0.parameters.properties.conditional.then`).Exists())
	require.False(t, gjson.GetBytes(got, `input.1.tools.0.parameters.properties.conditional.else`).Exists())
	require.False(t, gjson.GetBytes(got, `input.1.tools.0.parameters.properties.conditional.patternProperties`).Exists())
	require.False(t, gjson.GetBytes(got, `input.1.tools.1.parameters.properties.case.oneOf.0.properties.a.uniqueItems`).Exists())

	// 其它约束必须保留，不能被误删。
	require.Equal(t, "object", gjson.GetBytes(got, `tools.0.parameters.type`).String())
	require.Equal(t, "array", gjson.GetBytes(got, `tools.0.parameters.properties.ids.type`).String())
	require.Equal(t, "string", gjson.GetBytes(got, `tools.0.parameters.properties.ids.items.type`).String())
	require.True(t, gjson.GetBytes(got, `input.1.tools.0.parameters.required`).Exists())
	require.Equal(t, "ls", gjson.GetBytes(got, `input.1.tools.0.name`).String())
	require.Equal(t, "hi", gjson.GetBytes(got, `input.0.content`).String())
}

func TestSanitizeOpenAIResponsesToolSchemasLeavesCleanBodyUntouched(t *testing.T) {
	t.Parallel()

	body := []byte(`{"model":"gpt-6.3-astra","input":"hi","tools":[{"type":"function","name":"ls","parameters":{"type":"object","properties":{"p":{"type":"string"}}}}]}`)
	got, changed, err := sanitizeOpenAIResponsesToolSchemas(body)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, body, got)
}
