## ADDED Requirements

### Requirement: API Key 状态集合收敛

API key 的持久化状态集合 SHALL 仅包含 active / inactive / disabled / quota_exhausted（inactive 为用户 Keys 页开关直写的「手动停用」值，与 disabled 语义等价但来源不同）；真实过期 SHALL 由 `expires_at` 时间派生，
不使用存储态 `expired`。更新接口 SHALL 只接受合法状态值。

#### Scenario: 管理员无法写入未知状态

- **WHEN** 更新接口收到 status="frobnicated"
- **THEN** 请求被 400 拒绝，不会入库成为未知态

#### Scenario: 死值 expired 不再出现在读分支

- **WHEN** 鉴权与计费路径判断 API key 有效性
- **THEN** 分支中不存在对存储态 `expired` 的比较（过期一律由 expires_at 派生）
