-- Keep existing settings and issued cards intact. Old campaigns grant the
-- same minimum to both trial and ordinary subscribers until explicitly edited.
SET LOCAL lock_timeout = '2s';

CREATE OR REPLACE FUNCTION invite_boost_first_month(friend bigint, kind_name text, source bigint)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    owner_id bigint;
    moment timestamptz := clock_timestamp();
    campaign jsonb;
    quantity integer;
    minimum numeric;
    trial_amount numeric;
    target record;
BEGIN
    SELECT inviter_id INTO owner_id FROM user_affiliates WHERE user_id=friend;
    IF owner_id IS NULL OR owner_id=friend THEN RETURN; END IF;

    -- The primary key serializes simultaneous purchases on different channels.
    -- Remember the first month even when the inviter has no current entitlement.
    INSERT INTO invite_boost_first_months(invitee_id,inviter_id,source_kind,source_id,opened_at)
    VALUES (friend,owner_id,kind_name,source,moment) ON CONFLICT DO NOTHING;
    IF NOT FOUND THEN RETURN; END IF;

    -- Invalid campaign settings must never interrupt checkout.
    BEGIN
        SELECT value::jsonb INTO campaign FROM settings WHERE key='invite_boost';
        IF campaign->'enabled' IS DISTINCT FROM 'true'::jsonb THEN RETURN; END IF;
        quantity := (campaign->>'card_count')::integer;
        minimum := (campaign->>'min_amount_usd')::numeric;
        IF quantity IS NULL OR quantity NOT BETWEEN 2 AND 100 OR minimum IS NULL
           OR minimum NOT BETWEEN 50 AND 1000000 OR round(minimum,2) <> minimum THEN RETURN; END IF;
        trial_amount := minimum;
        IF campaign ? 'trial_amount_usd' THEN
            IF jsonb_typeof(campaign->'trial_amount_usd') <> 'number' THEN RETURN; END IF;
            trial_amount := (campaign->>'trial_amount_usd')::numeric;
            IF trial_amount NOT BETWEEN 0.01 AND 1000000 OR round(trial_amount,2) <> trial_amount THEN RETURN; END IF;
        END IF;
    EXCEPTION WHEN data_exception THEN RETURN;
    END;

    IF EXISTS (SELECT 1 FROM invite_boost_month_history h
               WHERE h.user_id=friend AND (h.kind,h.source_id) <> (kind_name,source))
       OR NOT EXISTS (SELECT 1 FROM users WHERE id=owner_id AND status='active' AND role='user' AND deleted_at IS NULL)
    THEN RETURN; END IF;

    -- One reward per friend even when the inviter holds multiple products.
    -- Prefer a monthly carpool with the highest frozen denomination, then an
    -- ordinary month, then a free trial. Never attach to a Claude weekly term.
    SELECT * INTO target FROM (
        SELECT t.id AS term_id, NULL::bigint AS sub_id, t.starts_at, t.expires_at,
               greatest(minimum,CASE WHEN t.plan_snapshot->>'boost_amount_usd' ~ '^[0-9]{1,12}([.][0-9]+)?$'
                   THEN (t.plan_snapshot->>'boost_amount_usd')::numeric END) AS amount,
               1 AS priority, t.scope_id AS scope
        FROM carpool_terms t JOIN groups g ON g.id=t.group_id
        WHERE t.user_id=owner_id AND t.status IN ('pending','active') AND t.starts_at<=moment AND t.expires_at>moment
          AND t.terminated_at IS NULL AND g.deleted_at IS NULL AND g.status='active'
          AND t.plan_snapshot->>'duration_days' IN ('28','29','30','31')
        UNION ALL
        SELECT NULL::bigint, s.id, s.starts_at, s.expires_at,
               CASE WHEN s.trial_quota_usd IS NULL THEN minimum ELSE trial_amount END,
               CASE WHEN s.trial_quota_usd IS NULL THEN 2 ELSE 3 END, 0
        FROM user_subscriptions s JOIN groups g ON g.id=s.group_id
        WHERE s.user_id=owner_id AND s.deleted_at IS NULL AND s.status='active'
          AND s.starts_at<=moment AND s.expires_at>moment
          AND g.deleted_at IS NULL AND g.status='active' AND g.subscription_type='subscription'
          AND g.subscription_quota_mode='windows'
          AND (s.trial_quota_usd IS NOT NULL
               OR round(extract(epoch FROM s.expires_at-s.starts_at)/86400) BETWEEN 28 AND 31
               OR EXISTS (SELECT 1 FROM payment_orders o WHERE o.user_id=s.user_id
                    AND o.subscription_group_id=s.group_id AND o.order_type='subscription'
                    AND o.subscription_days BETWEEN 28 AND 31 AND o.status='COMPLETED'
                    AND o.completed_at>=s.starts_at AND o.pay_amount>0 AND o.paid_at IS NOT NULL))
    ) candidates ORDER BY priority, amount DESC, scope, expires_at DESC, term_id, sub_id LIMIT 1;
    IF NOT FOUND THEN RETURN; END IF;

    INSERT INTO invite_boost_cards(inviter_id,invitee_id,slot,subscription_id,carpool_term_id,
                                   starts_at,expires_at,amount_usd,remaining_usd,created_at)
    SELECT owner_id,friend,n,target.sub_id,target.term_id,target.starts_at,target.expires_at,
           target.amount,target.amount,moment FROM generate_series(1,quantity) n;
END;
$$;
