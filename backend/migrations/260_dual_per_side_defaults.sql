-- Only adjust untouched seed rows from migration 258 on installations without
-- dual contracts. Live catalogs use versioned saves after the old process and
-- its shared leases have drained, preserving overrides and term snapshots.
SET LOCAL lock_timeout = '2s';
UPDATE carpool_plans p
SET default_concurrency = CASE WHEN code = 'two_seat' THEN 3 ELSE 2 END,
    updated_at = NOW()
WHERE scope_id = 3 AND version = 1
  AND (code, name, default_concurrency) IN (
      ('four_seat', 'Four-seat', 3),
      ('three_seat', 'Three-seat', 4),
      ('two_seat', 'Two-seat', 4)
  )
  AND NOT EXISTS (SELECT 1 FROM carpool_dual_terms)
  AND NOT EXISTS (SELECT 1 FROM carpool_plans newer
                  WHERE newer.scope_id = 3 AND newer.code = p.code AND newer.version > 1);
