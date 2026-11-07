## 1. 批1：可调度性谓词统一

- [x] 1.1 ops 看板可用性判定改调 `IsSchedulable`（含配额维度），删除内联四谓词手写版
- [x] 1.2 补 Go 谓词 vs BulkUpdate SQL 谓词的等价性对齐测试（样本矩阵：active/error/disabled × schedulable × terminations）
- [x] 1.3 两处 SQL 谓词注释指向唯一事实源（account_entity.go IsSchedulable）

## 2. 批2：死值清理

- [x] 2.1 查生产 DB 存量：api_keys.status='expired'、user_subscriptions.status='suspended'、redeem_codes.status='disabled'
- [x] 2.2 API key：删除 `expired` 常量与读分支（或按存量结论迁移）；IsActive 双常量族合一
- [x] 2.3 订阅：删除 `suspended` 死值与读分支
- [x] 2.4 兑换码 `disabled`：核实为管理员合法状态（RedeemView 批量更新 UI 有写入入口），**保留**；普查报告的"写入不可考"结论修正

## 3. 批3：管理员状态写入白名单

- [x] 3.1 账号三入口已有 oneof（active/inactive/error）；`StatusInactive` 正式化为域常量（导入/同步归一态），BulkUpdate SQL 的强制关闭调度分支扩入 inactive
- [x] 3.2 API key 更新 status 白名单（active/inactive/disabled/quota_exhausted——inactive 为用户 Keys 页开关直写值，正式化为域常量）

## 4. 批4：配额 fixed 模式对齐

- [x] 4.1 分析 Go 现算 vs SQL 信落库 reset_at 的分歧场景，选型落库值为准
- [x] 4.2 保存/更新路径确保 fixed reset_at 新鲜（复用 NormalizeFixedQuotaWindows）
- [x] 4.3 补对齐测试

## 5. 验证

- [x] 5.1 go build ./... + -tags unit 套件零新增回归（对照 HEAD 完整基线 94 失败：19 个非定价既有失败全部复现，定价债 75 个已清；`TestGatewayService_..._GeminiOAuthPreference` 为既有非确定测试——SelectionRNG 平局洗牌，8 次 5F/3P，与批次无关）
- [x] 5.2 部署验证（resolution/ops 看板口径/扣费单价零漂移）
