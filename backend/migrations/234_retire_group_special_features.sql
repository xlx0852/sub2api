-- 234: 下线上线后无实际用途的分组专属功能：
--   1) 分组用户级专属倍率 user_group_rate_multipliers（rate-multipliers / rpm-overrides）
--   2) 自定义 /v1/models 模型列表 models_list_config（仅影响列表展示）
--   3) 图片/视频生成计费覆盖配置（image_rate_* / image_price_* / video_rate_* / video_price_* / allow_image_generation）
--
-- 这些字段的代码已移除，数据库侧清空残留数据并删除 user_group_rate_multipliers 表。
DROP TABLE IF EXISTS user_group_rate_multipliers;

UPDATE groups
SET models_list_config = '{}'::jsonb,
    allow_image_generation = FALSE,
    image_rate_independent = FALSE,
    image_rate_multiplier = 1.0,
    image_price_1k = NULL,
    image_price_2k = NULL,
    image_price_4k = NULL,
    video_rate_independent = FALSE,
    video_rate_multiplier = 1.0,
    video_price_480p = NULL,
    video_price_720p = NULL,
    video_price_1080p = NULL,
    updated_at = NOW();
