-- Available channels / model plaza module retired: user-facing channel listing,
-- model catalog endpoint, public pricing catalog, handlers, and admin setting
-- switches were removed. Clean up the stale settings keys.
DELETE FROM settings
WHERE key IN (
    'available_channels_enabled',
    'model_plaza_enabled'
);
