-- Soft deletion is distinct from temporary suspension. Keep every plan ID
-- referenced by existing terms. Older readers still see enabled = false.
SET LOCAL lock_timeout = '2s';
ALTER TABLE carpool_plans ADD COLUMN IF NOT EXISTS archived_at TIMESTAMPTZ;
