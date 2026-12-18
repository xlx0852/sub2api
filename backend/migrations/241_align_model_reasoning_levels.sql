-- 241: 校正 DeepSeek 模型支持推理档位登记。
--
-- 背景：240 回填时只登记了 low/high/max，但 DeepSeek V4 官方 API 文档明确
-- 列出 none/low/high/max，并兼容接收 minimal/medium/xhigh/ultra 后由上游自行
-- 映射；生产近 24 小时已有近 3000 次 deepseek-v4.1-flash xhigh 请求。网关现在
-- 不再静默升降档，因此注册表必须登记全部可接受值，避免严格校验误伤正常流量。
--
-- 只修正仍等于 240 回填基线值的行，不覆盖运营已经手工维护的配置。

UPDATE models
SET supported_reasoning_levels = '["none","minimal","low","medium","high","xhigh","max","ultra"]'::jsonb
WHERE id IN (
        'deepseek-v4-pro',
        'deepseek-v4-flash',
        'deepseek-v4-flash-vision-exp',
        'deepseek-flash',
        'deepseek-v4.1-flash',
        'deepseek-v4.1-flash-free',
        'deepseek-v4.1-flash-ultra-fast'
    )
  AND supported_reasoning_levels = '["low","high","max"]'::jsonb;
