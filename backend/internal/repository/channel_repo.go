package repository

import (
	"database/sql"

	"github.com/Wei-Shaw/sub2api/internal/ports"
)

// channelRepository 是模型注册表与定价管线（成本基 / 修饰因子 / 各组售价）的数据访问实现。
// 名称沿用历史：这些能力早期挂在「渠道」下，渠道实体本身已于 250 迁移下线。
type channelRepository struct {
	db *sql.DB
}

// NewChannelRepository 创建模型注册表与定价管线的数据访问实例
func NewChannelRepository(db *sql.DB) ports.ChannelRepository {
	return &channelRepository{db: db}
}
