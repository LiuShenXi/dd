-- Dual GPT+Gemini carpool (scope_id = 3), per-tier default concurrency,
-- and independent Gemini / Dual user concurrency scopes.

-- 1.1 carpool_plans: allow scope_id IN (1, 2, 3)
DO $$
DECLARE
    con record;
BEGIN
    FOR con IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE t.relname = 'carpool_plans'
          AND n.nspname = current_schema()
          AND c.contype = 'c'
          AND pg_get_constraintdef(c.oid) ILIKE '%scope_id%'
    LOOP
        EXECUTE format('ALTER TABLE carpool_plans DROP CONSTRAINT IF EXISTS %I', con.conname);
    END LOOP;
END $$;

ALTER TABLE carpool_plans
    ADD CONSTRAINT carpool_plans_scope_id_check CHECK (scope_id IN (1, 2, 3));

-- 1.1 carpool_plans: add default_concurrency with one-time backfill (skipped on replay)
DO $$
DECLARE
    col_exists boolean;
BEGIN
    SELECT EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'carpool_plans'
          AND column_name = 'default_concurrency'
    ) INTO col_exists;

    IF NOT col_exists THEN
        ALTER TABLE carpool_plans
            ADD COLUMN default_concurrency INTEGER NOT NULL DEFAULT 2 CHECK (default_concurrency > 0);

        UPDATE carpool_plans
        SET default_concurrency = CASE
            WHEN scope_id = 3 THEN
                CASE WHEN code IN ('three_seat', 'two_seat') THEN 4 ELSE 3 END
            ELSE
                CASE WHEN code IN ('three_seat', 'two_seat') THEN 3 ELSE 2 END
        END;
    END IF;
END $$;

-- 1.1 carpool_plans: seed scope_id = 3 (Dual) latest tiers from scope_id = 1 (GPT)
INSERT INTO carpool_plans (
    scope_id, code, name, list_price_cny, weekly_quota_usd,
    duration_days, cycle_days, boost_ratio, boost_count, enabled,
    default_concurrency, version
)
SELECT DISTINCT ON (code)
    3,
    code,
    name,
    ROUND((list_price_cny * 2 * 0.70)::numeric, 2),
    ROUND((weekly_quota_usd * 0.70)::numeric, 8),
    duration_days,
    cycle_days,
    boost_ratio,
    boost_count,
    enabled,
    CASE WHEN code = 'four_seat' THEN 3 ELSE 4 END,
    1
FROM carpool_plans
WHERE scope_id = 1 AND code IN ('four_seat', 'three_seat', 'two_seat')
ORDER BY code, version DESC, id DESC
ON CONFLICT (scope_id, code, version) DO NOTHING;

-- 1.2 users: independent Gemini and Dual carpool concurrency columns + one-time Gemini backfill
DO $$
DECLARE
    gemini_col_exists boolean;
    dual_col_exists boolean;
BEGIN
    SELECT EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'users'
          AND column_name = 'gemini_carpool_concurrency'
    ) INTO gemini_col_exists;

    IF NOT gemini_col_exists THEN
        ALTER TABLE users ADD COLUMN gemini_carpool_concurrency INTEGER;
    END IF;

    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE t.relname = 'users'
          AND n.nspname = current_schema()
          AND c.conname = 'users_gemini_carpool_concurrency_positive'
    ) THEN
        ALTER TABLE users ADD CONSTRAINT users_gemini_carpool_concurrency_positive
            CHECK (gemini_carpool_concurrency IS NULL OR gemini_carpool_concurrency > 0);
    END IF;

    IF NOT gemini_col_exists THEN
        UPDATE users u
        SET gemini_carpool_concurrency = CASE
            WHEN latest.plan_code IN ('three_seat', 'two_seat') THEN 3
            ELSE 2
        END
        FROM (
            SELECT DISTINCT ON (t.user_id)
                t.user_id,
                COALESCE(NULLIF(t.plan_snapshot->>'code', ''), p.code) AS plan_code
            FROM carpool_terms t
            LEFT JOIN carpool_plans p ON p.id = t.plan_id
            WHERE t.scope_id = 2
              AND t.status IN ('active', 'pending')
            ORDER BY t.user_id,
                     CASE WHEN t.status = 'active' THEN 0 ELSE 1 END,
                     t.expires_at DESC,
                     t.id DESC
        ) latest
        WHERE u.id = latest.user_id
          AND u.gemini_carpool_concurrency IS NULL;
    END IF;

    SELECT EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'users'
          AND column_name = 'dual_carpool_concurrency'
    ) INTO dual_col_exists;

    IF NOT dual_col_exists THEN
        ALTER TABLE users ADD COLUMN dual_carpool_concurrency INTEGER;
    END IF;

    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE t.relname = 'users'
          AND n.nspname = current_schema()
          AND c.conname = 'users_dual_carpool_concurrency_positive'
    ) THEN
        ALTER TABLE users ADD CONSTRAINT users_dual_carpool_concurrency_positive
            CHECK (dual_carpool_concurrency IS NULL OR dual_carpool_concurrency > 0);
    END IF;
END $$;

-- 1.3 carpool_dual_terms & carpool_dual_payments
CREATE TABLE IF NOT EXISTS carpool_dual_terms (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    plan_id BIGINT NOT NULL REFERENCES carpool_plans(id),
    plan_snapshot JSONB NOT NULL,
    gpt_term_id BIGINT NOT NULL UNIQUE REFERENCES carpool_terms(id),
    gemini_term_id BIGINT NOT NULL UNIQUE REFERENCES carpool_terms(id),
    gpt_group_id BIGINT NOT NULL REFERENCES groups(id),
    gemini_group_id BIGINT NOT NULL REFERENCES groups(id),
    starts_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    status VARCHAR(32) NOT NULL CHECK (status IN ('pending', 'active', 'expired', 'terminated')),
    created_by BIGINT NOT NULL,
    notes TEXT,
    terminated_at TIMESTAMPTZ,
    terminated_by BIGINT,
    termination_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_carpool_dual_terms_user_status ON carpool_dual_terms(user_id, status, starts_at, expires_at);

CREATE TABLE IF NOT EXISTS carpool_dual_payments (
    id BIGSERIAL PRIMARY KEY,
    dual_term_id BIGINT NOT NULL REFERENCES carpool_dual_terms(id),
    amount_cny NUMERIC(20,2) NOT NULL CHECK (amount_cny > 0),
    payment_kind VARCHAR(16) NOT NULL CHECK (payment_kind IN ('payment', 'refund')),
    paid_at TIMESTAMPTZ NOT NULL,
    channel VARCHAR(64) NOT NULL,
    external_order_no VARCHAR(128),
    notes TEXT,
    recorded_by BIGINT NOT NULL,
    request_id VARCHAR(128) NOT NULL UNIQUE,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_carpool_dual_payments_term ON carpool_dual_payments(dual_term_id, recorded_at DESC);
