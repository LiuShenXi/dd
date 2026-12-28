-- Both settlement paths increment the three window counters in one UPDATE.
-- This trigger runs under the subscription row lock, in the same transaction
-- as usage deduplication. A reset/renewal must never replenish or spend a card.
SET LOCAL lock_timeout = '250ms';

CREATE OR REPLACE FUNCTION invite_boost_apply_windows()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    at_time timestamptz := clock_timestamp();
    charge numeric := NEW.daily_usage_usd - OLD.daily_usage_usd;
    base numeric;
    covered numeric;
BEGIN
    IF OLD.starts_at > at_time OR OLD.expires_at <= at_time OR NOT EXISTS (
        SELECT 1 FROM invite_boost_cards c
        WHERE c.subscription_id = OLD.id AND c.starts_at = OLD.starts_at
          AND c.inviter_id = OLD.user_id AND c.claimed_at <= at_time
          AND c.expires_at > at_time AND c.remaining_usd > 0
    ) THEN
        RETURN NEW;
    END IF;

    -- LEAST ignores nulls. Only positive group limits constrain the base
    -- allowance. The trial limit shares the lifetime weekly counter.
    SELECT greatest(0, least(
        charge,
        CASE WHEN g.daily_limit_usd > 0 THEN g.daily_limit_usd - OLD.daily_usage_usd END,
        CASE WHEN g.weekly_limit_usd > 0 THEN g.weekly_limit_usd - OLD.weekly_usage_usd END,
        CASE WHEN g.monthly_limit_usd > 0 THEN g.monthly_limit_usd - OLD.monthly_usage_usd END,
        OLD.trial_quota_usd - OLD.weekly_usage_usd
    )) INTO base
    FROM groups g WHERE g.id = OLD.group_id AND g.subscription_quota_mode = 'windows'
      AND g.subscription_type = 'subscription' AND g.deleted_at IS NULL;
    IF NOT FOUND OR base >= charge THEN
        RETURN NEW;
    END IF;

    covered := invite_boost_consume(OLD.user_id, NULL::bigint, OLD.id, OLD.starts_at, at_time, charge - base);
    -- Leave any excess on the existing counters, even for an oversized
    -- final request. Usage logs and API-key limits retain the full cost.
    NEW.daily_usage_usd := NEW.daily_usage_usd - covered;
    NEW.weekly_usage_usd := NEW.weekly_usage_usd - covered;
    NEW.monthly_usage_usd := NEW.monthly_usage_usd - covered;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS invite_boost_windows ON user_subscriptions;
CREATE TRIGGER invite_boost_windows
BEFORE UPDATE OF daily_usage_usd, weekly_usage_usd, monthly_usage_usd ON user_subscriptions
FOR EACH ROW WHEN (
    OLD.status = 'active' AND OLD.deleted_at IS NULL AND NEW.starts_at = OLD.starts_at
    AND NEW.daily_usage_usd > OLD.daily_usage_usd
    AND NEW.weekly_usage_usd - OLD.weekly_usage_usd = NEW.daily_usage_usd - OLD.daily_usage_usd
    AND NEW.monthly_usage_usd - OLD.monthly_usage_usd = NEW.daily_usage_usd - OLD.daily_usage_usd
) EXECUTE FUNCTION invite_boost_apply_windows();
