//go:build integration

package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestCarpoolShopSettingsIssueAndRedeem(t *testing.T) {
	f := newVoucherFixture(t)
	ctx := context.Background()
	svc := service.NewCarpoolService(f.repo)
	groups := domain.CarpoolShopGroups{GroupID: f.gpt}
	listing := service.CarpoolListingInput{CarpoolShopGroups: groups, BuyURL: "https://shop.example.invalid/product/one?sku=1"}
	batch := service.CarpoolVoucherInput{CarpoolShopGroups: groups, PlanID: f.plan, Count: 2, ExpiresInDays: 10}
	// Remove only the fixtures this test creates, including on repeat runs.
	t.Cleanup(func() {
		_, err := integrationDB.Exec("DELETE FROM carpool_shop_listings WHERE updated_by=$1", f.actor)
		require.NoError(t, err)
	})
	_, err := svc.IssueVouchers(ctx, f.actor, batch)
	require.ErrorIs(t, err, service.ErrCarpoolShopChanged)
	wrong := listing
	wrong.GroupID = f.gemini
	require.ErrorIs(t, svc.SaveShopListing(ctx, f.actor, f.plan, wrong), service.ErrCarpoolInvalidRelationship)
	require.NoError(t, svc.SaveShopListing(ctx, f.actor, f.plan, listing))
	catalog, err := svc.ShopListings(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, catalog)
	find := func(id int64) *domain.CarpoolShopItem {
		items, err := svc.Shop(ctx, f.user)
		require.NoError(t, err)
		for _, item := range items {
			if item.PlanID == id {
				return &item
			}
		}
		return nil
	}
	require.NotNil(t, find(f.plan))
	require.Equal(t, listing.BuyURL, find(f.plan).BuyURL)
	// A legacy group cannot deliver self-service keys, even if it was
	// converted after the product was configured.
	_, err = integrationDB.Exec("UPDATE groups SET subscription_type='carpool' WHERE id=$1", f.gpt)
	require.NoError(t, err)
	require.Nil(t, find(f.plan))
	require.ErrorIs(t, svc.SaveShopListing(ctx, f.actor, f.plan, listing), service.ErrCarpoolInvalidRelationship)
	_, err = svc.IssueVouchers(ctx, f.actor, batch)
	require.ErrorIs(t, err, service.ErrCarpoolInvalidRelationship)
	_, err = integrationDB.Exec("UPDATE groups SET subscription_type='standard' WHERE id=$1", f.gpt)
	require.NoError(t, err)
	_, err = integrationDB.Exec("UPDATE users SET balance=1 WHERE id=$1", f.user)
	require.NoError(t, err)
	require.Equal(t, "balance", find(f.plan).BlockedReason)
	require.Empty(t, find(f.plan).BuyURL)
	codes, err := svc.IssueVouchers(ctx, f.actor, batch)
	require.NoError(t, err)
	require.Len(t, codes, 2)
	require.NotEqual(t, codes[0], codes[1])
	records, err := svc.Vouchers(ctx, f.plan, 0)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(records), 2)
	require.NotNil(t, records[0].ExpiresAt)
	require.Equal(t, "unused", records[0].Status)
	require.True(t, strings.HasSuffix(strings.ReplaceAll(codes[1], "-", ""), records[0].CodeHint))
	require.NoError(t, svc.RevokeVoucher(ctx, f.actor, records[0].ID))
	_, err = svc.RedeemVoucher(ctx, f.user, codes[1])
	require.ErrorIs(t, err, service.ErrCarpoolVoucherInvalid)
	_, err = svc.RedeemVoucher(ctx, f.user, codes[0])
	require.ErrorIs(t, err, service.ErrCarpoolOpeningBalance)
	_, err = integrationDB.Exec("UPDATE users SET balance=0 WHERE id=$1", f.user)
	require.NoError(t, err)
	listing.BuyURL = ""
	require.NoError(t, svc.SaveShopListing(ctx, f.actor, f.plan, listing))
	require.Nil(t, find(f.plan))
	rec, err := svc.RedeemVoucher(ctx, f.user, " "+strings.ToLower(codes[0])+"\n")
	require.NoError(t, err)
	require.Equal(t, f.plan, rec.PlanID)
	require.False(t, rec.Renewed)
	require.ErrorIs(t, svc.RevokeVoucher(ctx, f.actor, records[1].ID), service.ErrCarpoolVoucherInvalid)
	records, err = svc.Vouchers(ctx, f.plan, records[0].ID)
	require.NoError(t, err)
	require.Equal(t, "used", records[0].Status)
	require.Equal(t, f.user, *records[0].UsedBy)
	dual := f.planID(t, domain.CarpoolDualScopeID, "four_seat")
	listing.BuyURL = "https://shop.example.invalid/dual"
	require.ErrorIs(t, svc.SaveShopListing(ctx, f.actor, dual, listing), service.ErrCarpoolInvalidRelationship)
	listing.GeminiGroupID = f.gemini
	require.NoError(t, svc.SaveShopListing(ctx, f.actor, dual, listing))
	require.Equal(t, "plan", find(dual).BlockedReason)
	require.Empty(t, find(dual).BuyURL)
	batch.PlanID = dual
	batch.GeminiGroupID = f.gemini
	batch.ExpiresInDays = 0
	batch.Count = 1
	codes, err = svc.IssueVouchers(ctx, f.actor, batch)
	require.NoError(t, err)
	require.Len(t, codes, 1)
	records, err = svc.Vouchers(ctx, dual, 0)
	require.NoError(t, err)
	require.Nil(t, records[0].ExpiresAt)
	dualRec, err := svc.RedeemVoucher(ctx, f.actor, codes[0])
	require.NoError(t, err)
	require.Equal(t, domain.CarpoolDualScopeID, dualRec.ScopeID)
	require.False(t, dualRec.Renewed)
	// Receipts stay visible to the buyer after a page refresh, independent of
	// what is (or is no longer) on sale. Include neither other buyers nor revocations.
	own, err := svc.RecentRedemptions(ctx, f.user)
	require.NoError(t, err)
	require.Len(t, own, 1)
	require.Equal(t, *rec, own[0].CarpoolVoucherResult)
	require.Len(t, own[0].CodeHint, 8)
	require.False(t, own[0].UsedAt.IsZero())
	other, err := svc.RecentRedemptions(ctx, f.actor)
	require.NoError(t, err)
	require.Len(t, other, 1)
	require.Equal(t, *dualRec, other[0].CarpoolVoucherResult)
	listing.GeminiGroupID = 0
	listing.BuyURL = "https://shop.example.invalid/product/one"
	require.NoError(t, svc.SaveShopListing(ctx, f.actor, f.plan, listing))
	require.NotEmpty(t, find(f.plan).BuyURL)
	_, err = integrationDB.Exec("DELETE FROM carpool_billing_bindings WHERE user_id=$1 AND scope_id=1", f.user)
	require.NoError(t, err)
	require.Equal(t, "group", find(f.plan).BlockedReason)
	require.Empty(t, find(f.plan).BuyURL)
}
