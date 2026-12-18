package admin

import "github.com/Wei-Shaw/sub2api/internal/service"

// ChannelHandler 汇总模型注册表与定价管线的管理端接口（模型、别名、各组售价、修饰因子、成本基）。
// 名称沿用历史：这些接口早期挂在「渠道」下；渠道/售价策略的 CRUD 已随实体下线。
type ChannelHandler struct {
	channelService *service.ChannelService
}

// NewChannelHandler creates a new admin channel handler
func NewChannelHandler(channelService *service.ChannelService) *ChannelHandler {
	return &ChannelHandler{channelService: channelService}
}
