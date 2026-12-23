-- A listing is tied to a plan version. Changing its link or delivery groups
-- must never redirect a previously sold voucher to another product.
SET LOCAL lock_timeout = '2s';

CREATE TABLE IF NOT EXISTS carpool_shop_listings (
    plan_id BIGINT PRIMARY KEY REFERENCES carpool_plans(id),
    group_id BIGINT NOT NULL REFERENCES groups(id),
    gemini_group_id BIGINT NOT NULL DEFAULT 0 CHECK (gemini_group_id >= 0 AND gemini_group_id <> group_id),
    buy_url TEXT NOT NULL DEFAULT '' CHECK (length(buy_url) <= 2048),
    updated_by BIGINT NOT NULL REFERENCES users(id),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS carpool_vouchers (
    id BIGSERIAL PRIMARY KEY,
    code_hash TEXT NOT NULL UNIQUE CHECK (length(code_hash) = 64),
    code_hint TEXT NOT NULL DEFAULT '' CHECK (length(code_hint) <= 8),
    plan_id BIGINT NOT NULL REFERENCES carpool_plans(id),
    group_id BIGINT NOT NULL REFERENCES groups(id),
    gemini_group_id BIGINT NOT NULL DEFAULT 0 CHECK (gemini_group_id >= 0 AND gemini_group_id <> group_id),
    created_by BIGINT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    revoked_by BIGINT REFERENCES users(id),
    used_by BIGINT REFERENCES users(id),
    used_at TIMESTAMPTZ,
    result JSONB,
    CHECK ((used_at IS NULL) = (used_by IS NULL)),
    CHECK ((used_at IS NULL) = (result IS NULL)),
    CHECK ((revoked_at IS NULL) = (revoked_by IS NULL)),
    CHECK (used_at IS NULL OR revoked_at IS NULL)
);

CREATE INDEX IF NOT EXISTS carpool_vouchers_plan_idx ON carpool_vouchers (plan_id, id DESC);

CREATE INDEX IF NOT EXISTS carpool_vouchers_user_idx ON carpool_vouchers (used_by, used_at DESC, id DESC)
    WHERE used_by IS NOT NULL;
