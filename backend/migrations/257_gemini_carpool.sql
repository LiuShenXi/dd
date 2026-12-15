-- Existing terms and immutable snapshots already carry their own scope (GPT = 1).
-- Copy the live, latest tiers exactly once. Future versions are per product.
ALTER TABLE carpool_plans ADD COLUMN IF NOT EXISTS scope_id BIGINT NOT NULL DEFAULT 1 CHECK (scope_id IN (1, 2));
ALTER TABLE carpool_plans DROP CONSTRAINT IF EXISTS carpool_plans_code_version_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_carpool_plans_scope_code_version ON carpool_plans(scope_id, code, version);

INSERT INTO carpool_plans (scope_id, code, name, list_price_cny, weekly_quota_usd, duration_days,
                           cycle_days, boost_ratio, boost_count, enabled, version)
SELECT DISTINCT ON (code) 2, code, name, list_price_cny, weekly_quota_usd, duration_days,
                          cycle_days, boost_ratio, boost_count, enabled, 1
FROM carpool_plans
WHERE scope_id = 1 AND code IN ('four_seat','three_seat','two_seat')
ORDER BY code, version DESC, id DESC
ON CONFLICT (scope_id, code, version) DO NOTHING;

ALTER TABLE carpool_billing_bindings ADD COLUMN IF NOT EXISTS scope_id BIGINT NOT NULL DEFAULT 1 CHECK (scope_id IN (1, 2));
ALTER TABLE carpool_billing_bindings DROP CONSTRAINT IF EXISTS carpool_billing_bindings_pkey;
ALTER TABLE carpool_billing_bindings ADD PRIMARY KEY (user_id, scope_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_carpool_binding_user_group ON carpool_billing_bindings(user_id, group_id);
