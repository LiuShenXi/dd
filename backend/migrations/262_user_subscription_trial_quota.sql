-- Existing subscriptions continue to use their group limits.
ALTER TABLE user_subscriptions
    ADD COLUMN IF NOT EXISTS trial_quota_usd numeric(20, 2)
    CHECK (trial_quota_usd > 0);

-- A revoked subscription still consumes the user's trial.
CREATE UNIQUE INDEX IF NOT EXISTS user_subscriptions_trial_once
    ON user_subscriptions (user_id) WHERE trial_quota_usd IS NOT NULL;
