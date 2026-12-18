package domain

// ModelRoutingFields 用量记录里的模型路由信息（嵌入到各平台的 RecordUsageInput 中）。
type ModelRoutingFields struct {
	// OriginalModel 客户端原始请求模型。
	OriginalModel string
	// ModelMappingChain 模型映射链描述，如 "a→b"：账号级映射把请求模型改写成另一上游模型时记录。
	ModelMappingChain string
}

// UsageModelRoutingFields 由请求模型与上游模型生成用量记录的模型路由字段。
// 两者一致（或未拿到上游模型）时映射链为空。
func UsageModelRoutingFields(reqModel, upstreamModel string) ModelRoutingFields {
	chain := ""
	if upstreamModel != "" && upstreamModel != reqModel {
		chain = reqModel + "→" + upstreamModel
	}
	return ModelRoutingFields{OriginalModel: reqModel, ModelMappingChain: chain}
}
