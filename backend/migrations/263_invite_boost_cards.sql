-- A single first paid month across direct checkout, shop vouchers and
-- recorded carpool payments. Each grant belongs to one existing term.
SET LOCAL lock_timeout = '250ms';

CREATE TABLE IF NOT EXISTS invite_boost_first_months (
    invitee_id bigint PRIMARY KEY,
    inviter_id bigint NOT NULL CHECK (inviter_id <> invitee_id),
    source_kind text NOT NULL,
    source_id bigint NOT NULL,
    opened_at timestamptz NOT NULL,
    UNIQUE (source_kind, source_id)
);

CREATE TABLE IF NOT EXISTS invite_boost_cards (
    id bigserial PRIMARY KEY,
    inviter_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    invitee_id bigint NOT NULL CHECK (invitee_id <> inviter_id),
    slot integer NOT NULL DEFAULT 1 CHECK (slot > 0),
    subscription_id bigint REFERENCES user_subscriptions(id) ON DELETE CASCADE,
    carpool_term_id bigint REFERENCES carpool_terms(id) ON DELETE CASCADE,
    starts_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    amount_usd numeric(22,10) NOT NULL CHECK (amount_usd > 0 AND amount_usd <> 'NaN'::numeric),
    remaining_usd numeric(22,10) NOT NULL CHECK (remaining_usd BETWEEN 0 AND amount_usd),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    claimed_at timestamptz,
    CHECK (num_nonnulls(subscription_id, carpool_term_id) = 1),
    CHECK (starts_at < expires_at),
    UNIQUE (invitee_id, slot)
);

CREATE INDEX IF NOT EXISTS invite_boost_owner_idx ON invite_boost_cards (inviter_id,id DESC);
CREATE INDEX IF NOT EXISTS invite_boost_subscription_idx
    ON invite_boost_cards (subscription_id,starts_at,expires_at,id)
    WHERE claimed_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS invite_boost_term_idx ON invite_boost_cards (carpool_term_id,expires_at,id)
    WHERE claimed_at IS NOT NULL AND remaining_usd > 0;

-- Called only from the normal usage settlement transaction, after usage
-- deduplication. No window reset can restore previously spent invite credit.
CREATE OR REPLACE FUNCTION invite_boost_consume(
    p_owner_id bigint, p_term_id bigint, p_subscription_id bigint, p_starts_at timestamptz,
    p_at timestamptz, p_cost numeric
) RETURNS numeric LANGUAGE plpgsql AS $$
DECLARE
    card record;
    taken numeric := 0;
    debit numeric;
BEGIN
    IF p_cost IS NULL OR p_cost <= 0 OR num_nonnulls(p_term_id, p_subscription_id) <> 1 THEN
        RETURN 0;
    END IF;
    FOR card IN
        SELECT id, remaining_usd FROM invite_boost_cards
        WHERE inviter_id = p_owner_id
          AND (carpool_term_id = p_term_id OR (subscription_id = p_subscription_id AND starts_at = p_starts_at))
          AND starts_at <= p_at AND claimed_at <= p_at AND expires_at > p_at AND remaining_usd > 0
        ORDER BY expires_at,id FOR UPDATE
    LOOP
        debit := least(p_cost - taken, card.remaining_usd);
        UPDATE invite_boost_cards SET remaining_usd = remaining_usd - debit WHERE id = card.id;
        taken := taken + debit;
        EXIT WHEN taken >= p_cost;
    END LOOP;
    RETURN taken;
END;
$$;

-- A receipt that predates the campaign must not turn a renewal into a first
-- purchase. Inspect only the referred user's history, never backfill cards.
CREATE OR REPLACE VIEW invite_boost_month_history AS
    SELECT user_id, 'order'::text AS kind, id AS source_id
    FROM payment_orders
    WHERE order_type = 'subscription' AND paid_at IS NOT NULL AND pay_amount > 0
      AND completed_at IS NOT NULL AND subscription_days BETWEEN 28 AND 31
      AND subscription_quota_snapshot IS NULL
    UNION ALL
    SELECT v.used_by, 'voucher', v.id FROM carpool_vouchers v
    JOIN carpool_plans p ON p.id=v.plan_id
    WHERE v.used_at IS NOT NULL AND p.duration_days BETWEEN 28 AND 31
      AND v.result->'renewed'='false'::jsonb
    UNION ALL
    SELECT t.user_id, 'carpool', t.id FROM carpool_terms t
    WHERE t.source_mode = 'new' AND t.plan_snapshot->>'duration_days' IN ('28','29','30','31')
      AND t.starts_at<=statement_timestamp() AND (t.terminated_at IS NULL OR t.terminated_at>=t.starts_at)
      AND EXISTS (SELECT 1 FROM carpool_payments p WHERE p.term_id=t.id AND p.payment_kind='payment')
    UNION ALL
    SELECT t.user_id, 'dual', t.id FROM carpool_dual_terms t
    WHERE t.plan_snapshot->>'duration_days' IN ('28','29','30','31')
      AND t.starts_at<=statement_timestamp() AND (t.terminated_at IS NULL OR t.terminated_at>=t.starts_at)
      AND EXISTS (SELECT 1 FROM carpool_dual_payments p WHERE p.dual_term_id=t.id AND p.payment_kind='payment');

CREATE OR REPLACE FUNCTION invite_boost_first_month(friend bigint, kind_name text, source bigint)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    owner_id bigint;
    moment timestamptz := clock_timestamp();
    campaign jsonb;
    quantity integer;
    minimum numeric;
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
        SELECT NULL::bigint, s.id, s.starts_at, s.expires_at, minimum,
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

-- Triggers run in the opening transaction. Rollback or replay cannot leave
-- orphan grants. A shop ST- receipt counts even without a local payment row.
CREATE OR REPLACE FUNCTION invite_boost_on_opening()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    friend bigint;
    single_id bigint;
    dual_id bigint;
BEGIN
    IF TG_TABLE_NAME='payment_orders' THEN
        -- A failed refund can restore COMPLETED on an old order.
        IF (TG_OP='INSERT' OR OLD.completed_at IS NULL) AND NEW.completed_at IS NOT NULL
           AND NEW.paid_at IS NOT NULL AND NEW.pay_amount>0 AND NEW.subscription_days BETWEEN 28 AND 31
           AND NEW.subscription_quota_snapshot IS NULL THEN
            PERFORM invite_boost_first_month(NEW.user_id,'order',NEW.id);
        END IF;
        RETURN NEW;
    ELSIF TG_TABLE_NAME='carpool_vouchers' THEN
        IF NEW.used_at IS NOT NULL AND NEW.result->'renewed'='false'::jsonb AND EXISTS (
            SELECT 1 FROM carpool_plans WHERE id=NEW.plan_id AND duration_days BETWEEN 28 AND 31
        ) THEN
            PERFORM invite_boost_first_month(NEW.used_by,'voucher',NEW.id);
        END IF;
        RETURN NEW;
    ELSIF TG_TABLE_NAME='carpool_terms' THEN
        -- Only the child terms transition to active on a prepaid dual plan.
        SELECT id INTO dual_id FROM carpool_dual_terms WHERE gpt_term_id=NEW.id OR gemini_term_id=NEW.id;
        IF NOT FOUND THEN single_id := NEW.id; END IF;
    ELSIF TG_TABLE_NAME='carpool_payments' THEN
        IF NEW.payment_kind <> 'payment' OR EXISTS (SELECT 1 FROM carpool_payments
            WHERE term_id=NEW.term_id AND payment_kind='payment' AND id<>NEW.id) THEN RETURN NEW; END IF;
        single_id := NEW.term_id;
    ELSE
        IF NEW.payment_kind <> 'payment' OR EXISTS (SELECT 1 FROM carpool_dual_payments
            WHERE dual_term_id=NEW.dual_term_id AND payment_kind='payment' AND id<>NEW.id) THEN RETURN NEW; END IF;
        dual_id := NEW.dual_term_id;
    END IF;

    IF single_id IS NOT NULL THEN
        SELECT t.user_id INTO friend FROM carpool_terms t
        WHERE t.id=single_id AND t.source_mode='new' AND t.status IN ('active','pending')
          AND t.starts_at<=clock_timestamp() AND t.expires_at>clock_timestamp()
          AND t.plan_snapshot->>'duration_days' IN ('28','29','30','31')
          AND (SELECT sum(CASE WHEN payment_kind='payment' THEN amount_cny ELSE -amount_cny END)
               FROM carpool_payments WHERE term_id=t.id)>0;
        IF FOUND THEN PERFORM invite_boost_first_month(friend,'carpool',single_id); END IF;
    ELSE
        SELECT t.user_id INTO friend FROM carpool_dual_terms t
        WHERE t.id=dual_id AND t.status IN ('active','pending')
          AND t.starts_at<=clock_timestamp() AND t.expires_at>clock_timestamp()
          AND t.plan_snapshot->>'duration_days' IN ('28','29','30','31')
          AND (SELECT sum(CASE WHEN payment_kind='payment' THEN amount_cny ELSE -amount_cny END)
               FROM carpool_dual_payments WHERE dual_term_id=t.id)>0;
        IF FOUND THEN PERFORM invite_boost_first_month(friend,'dual',dual_id); END IF;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER invite_boost_paid_order AFTER INSERT OR UPDATE OF status ON payment_orders
    FOR EACH ROW WHEN (NEW.status='COMPLETED' AND NEW.order_type='subscription') EXECUTE FUNCTION invite_boost_on_opening();
CREATE TRIGGER invite_boost_shop AFTER UPDATE OF used_by ON carpool_vouchers
    FOR EACH ROW WHEN (OLD.used_by IS NULL AND NEW.used_by IS NOT NULL) EXECUTE FUNCTION invite_boost_on_opening();
CREATE TRIGGER invite_boost_carpool AFTER INSERT ON carpool_payments
    FOR EACH ROW EXECUTE FUNCTION invite_boost_on_opening();
CREATE TRIGGER invite_boost_dual AFTER INSERT ON carpool_dual_payments
    FOR EACH ROW EXECUTE FUNCTION invite_boost_on_opening();
CREATE TRIGGER invite_boost_carpool_activation AFTER UPDATE OF status ON carpool_terms
    FOR EACH ROW WHEN (OLD.status='pending' AND NEW.status='active') EXECUTE FUNCTION invite_boost_on_opening();
