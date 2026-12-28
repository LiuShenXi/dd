package repository

import (
	"context"
	"database/sql"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// The subscription id can survive a trial-to-paid conversion. Comparing the
// original start and expiry prevents both conversion and extension carryover.
const inviteBoostSelect = `
SELECT c.id,c.amount_usd,c.remaining_usd,c.created_at,least(c.expires_at,s.expires_at,t.expires_at),c.claimed_at,
       CASE WHEN c.remaining_usd=0 THEN 'used'
            WHEN g.id IS NULL OR g.deleted_at IS NOT NULL OR g.status <> 'active'
              OR (s.id IS NULL AND t.id IS NULL) OR c.expires_at<=clock_timestamp() THEN 'expired'
            WHEN c.claimed_at IS NULL THEN 'available' ELSE 'active' END,
       coalesce(g.name,''),coalesce(s.group_id,0)
FROM invite_boost_cards c
LEFT JOIN user_subscriptions s ON s.id=c.subscription_id AND s.user_id=c.inviter_id
    AND s.starts_at=c.starts_at AND s.status='active' AND s.deleted_at IS NULL
    AND s.starts_at<=clock_timestamp() AND s.expires_at>clock_timestamp()
LEFT JOIN carpool_terms t ON t.id=c.carpool_term_id AND t.user_id=c.inviter_id
    AND t.status IN ('pending','active') AND t.terminated_at IS NULL
    AND t.starts_at<=clock_timestamp() AND t.expires_at>clock_timestamp()
LEFT JOIN groups g ON g.id=coalesce(s.group_id,t.group_id)
WHERE c.inviter_id=$1`

func scanInviteBoostCard(rows *sql.Rows) (service.InviteBoostCard, error) {
	var card service.InviteBoostCard
	err := rows.Scan(&card.ID, &card.AmountUSD, &card.RemainingUSD, &card.CreatedAt, &card.ExpiresAt, &card.ClaimedAt,
		&card.Status, &card.GroupName, &card.GroupID)
	return card, err
}

func (r *affiliateRepository) ListInviteBoosts(ctx context.Context, userID int64) ([]service.InviteBoostCard, error) {
	rows, err := r.client.QueryContext(ctx, inviteBoostSelect+" ORDER BY c.id DESC", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cards := make([]service.InviteBoostCard, 0)
	for rows.Next() {
		card, err := scanInviteBoostCard(rows)
		if err != nil {
			return nil, err
		}
		cards = append(cards, card)
	}
	return cards, rows.Err()
}

func (r *affiliateRepository) ClaimInviteBoost(ctx context.Context, userID, cardID int64) (*service.InviteBoostCard, error) {
	var card service.InviteBoostCard
	err := r.withTx(ctx, func(ctx context.Context, client *dbent.Client) error {
		rows, err := client.QueryContext(ctx, inviteBoostSelect+" AND c.id=$2 FOR UPDATE OF c", userID, cardID)
		if err != nil {
			return err
		}
		defer rows.Close()
		if !rows.Next() {
			if err := rows.Err(); err != nil {
				return err
			}
			return service.ErrInviteBoostUnavailable
		}
		card, err = scanInviteBoostCard(rows)
		if err != nil {
			return err
		}
		if err = rows.Close(); err != nil {
			return err
		}
		if card.Status == "expired" {
			return service.ErrInviteBoostUnavailable
		}
		if card.ClaimedAt != nil {
			return nil
		}
		claimed, err := client.QueryContext(ctx, `UPDATE invite_boost_cards SET claimed_at=clock_timestamp()
			WHERE id=$1 AND inviter_id=$2 AND claimed_at IS NULL AND clock_timestamp()<$3
			RETURNING claimed_at`, cardID, userID, card.ExpiresAt)
		if err != nil {
			return err
		}
		defer claimed.Close()
		if !claimed.Next() {
			if err := claimed.Err(); err != nil {
				return err
			}
			return service.ErrInviteBoostUnavailable
		}
		card.Status = "active"
		return claimed.Scan(&card.ClaimedAt)
	})
	if err != nil {
		return nil, err
	}
	return &card, nil
}
