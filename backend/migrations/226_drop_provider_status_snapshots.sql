-- 226: 下架 OpenAI 官方状态观测模块后，删除只被该模块使用的 provider_status_snapshots 表。
--
-- 背景：Ops 仪表盘的「OpenAI 官方状态」卡片、错误趋势图的官方事件相关性提示、
-- 后台 OpenAIStatusCollectorService 轮询与两个 admin 接口整体下线。表里只存这些
-- 采集快照，没有其它消费者，因此随模块一并删除。
--
-- 幂等：DROP TABLE / INDEX 均带 IF EXISTS。

DROP TABLE IF EXISTS provider_status_snapshots;
