-- 003_user_settings.sql
-- Synced user preferences (GET/PUT /api/v1/settings) are stored as JSONB on users.
-- The settings repository has always read/written users.settings, but no earlier migration
-- created the column, so a freshly built database answered 500 on /settings.
-- IF NOT EXISTS keeps this safe for databases where the column was added by hand.

ALTER TABLE users ADD COLUMN IF NOT EXISTS settings JSONB NOT NULL DEFAULT '{}'::jsonb;
