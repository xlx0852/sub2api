-- TypeSafe AI Jev（System One 协议）模型与定价种子。
-- 协议：POST /v1/systemone（state + 类型化 questions → 结构化答案），
-- 与 chat/messages/responses 完全不同，由专用 handler 承载。
-- 计费：仅 input token 计价（$42/Btok = 4.2e-8 USD/token），output token 免费。

INSERT INTO models (id, platform, display_name, family, owned_by, context_window, max_context_window, media, is_reasoning, enabled, retired, is_default_chat, is_default_test, upstream_id, notes)
VALUES
  ('jev-1.13.0', 'typesafe', 'Jev 1.13', 'jev', 'typesafe', 65536, 262144, '{"image": true}'::jsonb, FALSE, TRUE, FALSE, FALSE, FALSE, 'jev-1.13.0', 'System One; Choice/Score/Noul only; images preview'),
  ('jev-1.14.0', 'typesafe', 'Jev 1.14', 'jev', 'typesafe', 65536, 262144, '{"image": true}'::jsonb, FALSE, TRUE, FALSE, TRUE, FALSE, 'jev-1.14.0', 'System One; adds Box question type; images preview')
ON CONFLICT (id) DO NOTHING;

-- 别名：jev-latest 指向当前最新（1.14）。
INSERT INTO model_aliases (alias, platform, model_id, kind)
VALUES ('jev-latest', 'typesafe', 'jev-1.14.0', 'alias')
ON CONFLICT (alias, platform) DO NOTHING;

-- 定价行：USD / manual / 仅输入计价（output_price = 0）。
-- $42 per Btok = 42 / 1e9 = 4.2e-8 per token。
INSERT INTO model_prices (model_id, group_id, billing_mode, currency, fx_mode, input_price, output_price, cache_write_price, cache_read_price, input_price_priority, output_price_priority, image_output_price)
VALUES
  ('jev-1.13.0', NULL, 'token', 'USD', 'manual', 4.2e-08, 0, 0, 0, NULL, NULL, NULL),
  ('jev-1.14.0', NULL, 'token', 'USD', 'manual', 4.2e-08, 0, 0, 0, NULL, NULL, NULL)
ON CONFLICT (model_id) WHERE group_id IS NULL DO NOTHING;
