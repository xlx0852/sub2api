package handler

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// APIKeyHandler 的 gatewayService 是构造后注入的（创建 Key 时要解析分组可用模型）。
// 历史实现把这行注入当生成后手工补丁挂在 wire_gen.go 里，任何一次 `wire` 重新生成
// 都会静默丢失，症状是 Key 响应里的模型清单变空而不报错。本测试锁住正式 provider
// 的注入行为。
func TestProvideAPIKeyHandlerInjectsGatewayService(t *testing.T) {
	gatewayService := &service.GatewayService{}

	h := ProvideAPIKeyHandler(nil, nil, gatewayService)

	require.NotNil(t, h)
	require.Same(t, gatewayService, h.gatewayService,
		"ProvideAPIKeyHandler must wire GatewayService into the handler")
}

// 未注入时也必须是安全的 nil：调用点依赖这个判断决定是否解析模型清单。
func TestAPIKeyHandlerWithoutGatewayServiceIsNil(t *testing.T) {
	h := NewAPIKeyHandler(nil, nil)

	require.NotNil(t, h)
	require.Nil(t, h.gatewayService)
}
