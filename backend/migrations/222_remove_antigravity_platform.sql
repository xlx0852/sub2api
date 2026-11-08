-- Antigravity 平台下线（openspec: remove-antigravity-platform）
--
-- 生产环境已无 antigravity 账号（0 个），仅剩 1 个空分组。本迁移清理残留：
--   1. 解绑并删除 antigravity 分组
--   2. 清理 antigravity 账号（如存在，先软删再解绑；生产为 0）
--   3. 移除 antigravity 专属的模型定价行（如有）
--
-- 幂等：全部带条件，重复执行无副作用。

-- 1) 解绑 antigravity 分组的账号关联
DELETE FROM account_groups
WHERE group_id IN (SELECT id FROM groups WHERE platform = 'antigravity');

-- 2) 删除 antigravity 分组
DELETE FROM groups WHERE platform = 'antigravity';

-- 3) 软删残留的 antigravity 账号（保留审计痕迹，不物理删除）
UPDATE accounts
SET deleted_at = NOW(), schedulable = FALSE
WHERE platform = 'antigravity' AND deleted_at IS NULL;

-- 4) 清理 antigravity 专属模型定价行（模型 ID 以 antigravity 前缀或专属命名）
DELETE FROM model_prices
WHERE model_id IN (
  SELECT id FROM models WHERE platform = 'antigravity'
);

-- 5) 退役 antigravity 平台的模型条目
UPDATE models SET enabled = FALSE, retired = TRUE WHERE platform = 'antigravity';
