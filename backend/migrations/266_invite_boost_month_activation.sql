-- A month starts when the subscription becomes usable. Offline receipts are
-- bookkeeping, and a shop voucher creates the same term as an admin opening.
SET LOCAL lock_timeout = '250ms';

-- Keep the completed checkout history (including older renewed subscriptions).
-- Count actual terms even if no money changed hands. Future renewals and the
-- still-pending side of a dual card must not hide the first activation.
CREATE OR REPLACE VIEW invite_boost_month_history AS
    SELECT user_id, 'order'::text AS kind, id AS source_id
    FROM payment_orders
    WHERE order_type='subscription' AND paid_at IS NOT NULL AND pay_amount>0
      AND completed_at IS NOT NULL AND subscription_days BETWEEN 28 AND 31
      AND subscription_quota_snapshot IS NULL
    UNION ALL
    SELECT t.user_id, 'carpool', t.id FROM carpool_terms t
    WHERE t.source_mode='new' AND t.plan_snapshot->>'duration_days' IN ('28','29','30','31')
      AND t.status<>'pending' AND t.starts_at<=statement_timestamp()
      AND (t.terminated_at IS NULL OR t.terminated_at>=t.starts_at)
    UNION ALL
    SELECT s.user_id, 'subscription', s.id FROM user_subscriptions s
    JOIN groups g ON g.id=s.group_id
    WHERE s.trial_quota_usd IS NULL AND s.starts_at<=statement_timestamp()
      AND g.subscription_type='subscription' AND g.subscription_quota_mode='windows'
      AND round(extract(epoch FROM s.expires_at-s.starts_at)/86400) BETWEEN 28 AND 31;

-- ST- and dual openings both create carpool_terms. The first active side wins
-- the existing invitee primary key, even if both sides open in one transaction.
DROP TRIGGER IF EXISTS invite_boost_shop ON carpool_vouchers;
DROP TRIGGER IF EXISTS invite_boost_carpool ON carpool_payments;
DROP TRIGGER IF EXISTS invite_boost_dual ON carpool_dual_payments;
DROP TRIGGER IF EXISTS invite_boost_carpool_activation ON carpool_terms;
DROP TRIGGER IF EXISTS invite_boost_subscription_activation ON user_subscriptions;

CREATE OR REPLACE FUNCTION invite_boost_on_opening()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    moment timestamptz := clock_timestamp();
BEGIN
    IF TG_TABLE_NAME='payment_orders' THEN
        -- Keep checkout completion for purchases that extend an existing row.
        IF (TG_OP='INSERT' OR OLD.completed_at IS NULL) AND NEW.completed_at IS NOT NULL
           AND NEW.paid_at IS NOT NULL AND NEW.pay_amount>0 AND NEW.subscription_days BETWEEN 28 AND 31
           AND NEW.subscription_quota_snapshot IS NULL THEN
            PERFORM invite_boost_first_month(NEW.user_id,'order',NEW.id);
        END IF;
        RETURN NEW;
    END IF;

    IF NEW.starts_at>moment OR NEW.expires_at<=moment THEN RETURN NEW; END IF;
    IF TG_TABLE_NAME='carpool_terms' THEN
        IF TG_OP='INSERT' OR OLD.status='pending' THEN
            PERFORM invite_boost_first_month(NEW.user_id,'carpool',NEW.id);
        END IF;
    ELSE
        -- A trial conversion can reuse the subscription row. A routine expiry
        -- extension or a resume of the same term is not a new opening.
        IF TG_OP='UPDATE' AND OLD.starts_at=NEW.starts_at AND OLD.trial_quota_usd IS NULL THEN
            RETURN NEW;
        END IF;
        IF EXISTS (SELECT 1 FROM groups WHERE id=NEW.group_id AND deleted_at IS NULL
                   AND status='active' AND subscription_type='subscription'
                   AND subscription_quota_mode='windows') THEN
            PERFORM invite_boost_first_month(NEW.user_id,'subscription',NEW.id);
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER invite_boost_carpool_activation AFTER INSERT OR UPDATE OF status ON carpool_terms
    FOR EACH ROW WHEN (NEW.status='active' AND NEW.terminated_at IS NULL AND NEW.source_mode='new'
        AND NEW.plan_snapshot->>'duration_days' IN ('28','29','30','31'))
    EXECUTE FUNCTION invite_boost_on_opening();

CREATE TRIGGER invite_boost_subscription_activation
    AFTER INSERT OR UPDATE OF starts_at,trial_quota_usd ON user_subscriptions
    FOR EACH ROW WHEN (NEW.status='active' AND NEW.deleted_at IS NULL AND NEW.trial_quota_usd IS NULL
        AND round(extract(epoch FROM NEW.expires_at-NEW.starts_at)/86400) BETWEEN 28 AND 31)
    EXECUTE FUNCTION invite_boost_on_opening();
