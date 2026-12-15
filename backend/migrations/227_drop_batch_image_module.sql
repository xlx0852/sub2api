-- Batch image (batch_image_*) is fully retired: providers, worker/queue,
-- settlement/download, handlers and admin UI were removed earlier. Only the
-- storage columns and tables were kept to avoid a schema migration. Drop them
-- now that no code path references them.
DROP TABLE IF EXISTS batch_image_events;
DROP TABLE IF EXISTS batch_image_items;
DROP TABLE IF EXISTS batch_image_jobs;

ALTER TABLE groups
    DROP COLUMN IF EXISTS allow_batch_image_generation,
    DROP COLUMN IF EXISTS batch_image_discount_multiplier,
    DROP COLUMN IF EXISTS batch_image_hold_multiplier;
