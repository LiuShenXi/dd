-- Manual grants are local to a term. Existing supplements already included in
-- plan_snapshot.boost_count stay there, so upgrading never grants them twice.
ALTER TABLE carpool_terms
    ADD COLUMN IF NOT EXISTS boost_granted INTEGER NOT NULL DEFAULT 0 CHECK (boost_granted >= 0);

-- Replace the fixed three-slot limit (and any historical per-term exceptions)
-- without rewriting ledger rows or dropping the unique (term_id, boost_slot) index.
ALTER TABLE carpool_ledger DROP CONSTRAINT IF EXISTS carpool_ledger_boost_slot_check;
ALTER TABLE carpool_ledger ADD CONSTRAINT carpool_ledger_boost_slot_check CHECK (boost_slot > 0);

CREATE OR REPLACE FUNCTION carpool_check_boost_entitlement() RETURNS TRIGGER AS $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM carpool_terms
        WHERE id = NEW.term_id
          AND NEW.boost_slot <= (plan_snapshot->>'boost_count')::bigint + boost_granted
    ) THEN
        RAISE EXCEPTION 'boost slot exceeds term entitlement' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS carpool_ledger_boost_entitlement ON carpool_ledger;
CREATE TRIGGER carpool_ledger_boost_entitlement
    BEFORE INSERT OR UPDATE OF term_id, boost_slot ON carpool_ledger
    FOR EACH ROW WHEN (NEW.boost_slot IS NOT NULL)
    EXECUTE FUNCTION carpool_check_boost_entitlement();
