package service

// floatPtr 是测试里构造可选价格字段的辅助（不带构建标签，unit 与非 unit 测试共用）。
func floatPtr(v float64) *float64 { return &v }
