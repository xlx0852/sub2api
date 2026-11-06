package service

import "context"

// 定价管线开关已随双跑收口退役（openspec: retire-legacy-pricing-layers 5.1）。
//
// 历史上 pricing_pipeline 有 legacy / shadow / unified 三态，用于灰度期在旧链路与统一
// 管线之间切换并比对。生产自 2026-11-06 起稳定运行 unified，比对日志连续为空，三态
// 已无切换意义——保留开关只会让人误以为可以回退到一条不再维护的路径。
//
// 现在统一管线是唯一路径。legacy 解析链仍在代码里作为「统一管线数据不足时」的兜底
//（例如 fx_auto 行缺成本基），但不再由外部配置选择。

// billingSettingsReader 是计费侧读取运维开关的最小依赖，避免 service 之间硬耦合。
type billingSettingsReader interface {
	GetRawValue(ctx context.Context, key string) (string, error)
}

// SetSettingsReader 注入设置读取器（由依赖注入在启动时调用，可为 nil）。
func (s *BillingService) SetSettingsReader(reader billingSettingsReader) {
	if s == nil {
		return
	}
	s.settingsReader = reader
}

// resolvePipelineMode 恒为 unified。
//
// 保留函数签名而不是内联常量：计费路径、诊断与测试都通过它表达「当前管线」，
// 将来若再引入新模式，只有这一处需要改。
func (s *BillingService) resolvePipelineMode(ctx context.Context) string {
	_ = ctx
	return PricingPipelineUnified
}
