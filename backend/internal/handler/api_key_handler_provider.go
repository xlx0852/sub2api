package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// ProvideAPIKeyHandler 构造 APIKeyHandler 并注入网关服务。
//
// APIKeyHandler 在创建/查询 Key 时需要解析分组的可用模型清单，因此依赖
// GatewayService；而 GatewayService 的依赖链更长。历史上这行注入是生成后手工补在
// wire_gen.go 里的，任何一次 `wire` 重新生成都会被冲掉，而丢失后的症状很隐蔽：
// Key 响应里的模型清单静默变空（调用点用 nil 判断，不报错）。
//
// 改成正式 provider 后由 wire 自行推导构造顺序，重生成不再丢失。
func ProvideAPIKeyHandler(
	apiKeyService *service.APIKeyService,
	idempotency *service.IdempotencyCoordinator,
	gatewayService *service.GatewayService,
) *APIKeyHandler {
	h := NewAPIKeyHandler(apiKeyService, idempotency)
	h.SetGatewayService(gatewayService)
	return h
}
