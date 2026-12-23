package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var (
	carpoolCredentialKey     = regexp.MustCompile(`(?i)token|password|passwd|secret|api[_-]?key|authorization`)
	ErrCarpoolVoucherInvalid = infraerrors.BadRequest("CARPOOL_VOUCHER_INVALID", "Invalid, expired or already redeemed carpool voucher")
	ErrCarpoolShopChanged    = infraerrors.Conflict("CARPOOL_SHOP_CHANGED", "Plan or delivery groups changed. Refresh the shop settings before issuing codes")
)

type CarpoolShopRepository interface {
	RecentCarpoolRedemptions(context.Context, int64) ([]domain.CarpoolRedemption, error)
	ListCarpoolShop(context.Context, int64) ([]domain.CarpoolShopListing, error)
	SaveCarpoolListing(context.Context, int64, int64, CarpoolListingInput) error
	IssueCarpoolVouchers(context.Context, int64, CarpoolVoucherInput, []domain.CarpoolVoucherDigest) error
	ListCarpoolVouchers(context.Context, int64, int64) ([]domain.CarpoolVoucherRecord, error)
	RevokeCarpoolVoucher(context.Context, int64, int64) error
	RedeemCarpoolVoucher(context.Context, int64, string) (*domain.CarpoolVoucherResult, error)
}

type CarpoolListingInput struct {
	domain.CarpoolShopGroups
	BuyURL string `json:"buy_url"`
}

type CarpoolVoucherInput struct {
	domain.CarpoolShopGroups
	PlanID        int64 `json:"plan_id"`
	Count         int   `json:"count"`
	ExpiresInDays int   `json:"expires_in_days"`
}

func (s *CarpoolService) ShopListings(ctx context.Context) ([]domain.CarpoolShopListing, error) {
	return s.repo.ListCarpoolShop(ctx, 0)
}

func (s *CarpoolService) Shop(ctx context.Context, userID int64) ([]domain.CarpoolShopItem, error) {
	if userID <= 0 {
		return nil, ErrCarpoolInvalidRelationship
	}
	listings, err := s.repo.ListCarpoolShop(ctx, userID)
	if err != nil {
		return nil, err
	}
	items := make([]domain.CarpoolShopItem, 0, len(listings))
	for _, listing := range listings {
		if listing.BuyURL == "" || !validCarpoolBuyURL(listing.BuyURL) {
			continue
		}
		item := listing.CarpoolShopItem
		if item.BlockedReason != "" {
			item.BuyURL = ""
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *CarpoolService) RecentRedemptions(ctx context.Context, userID int64) ([]domain.CarpoolRedemption, error) {
	if userID <= 0 {
		return nil, ErrCarpoolInvalidRelationship
	}
	return s.repo.RecentCarpoolRedemptions(ctx, userID)
}

// Shop links are public and opened in a separate browser tab. Never append
// session information or accept an administrative link with credentials.
func validCarpoolBuyURL(raw string) bool {
	if len(raw) > 2048 || strings.Contains(raw, "\\") || strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return false
	}
	if port := u.Port(); port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return false
		}
	}
	if carpoolCredentialKey.MatchString(u.Fragment) {
		return false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for key := range query {
		if carpoolCredentialKey.MatchString(key) {
			return false
		}
	}
	return true
}

func (s *CarpoolService) SaveShopListing(ctx context.Context, actorID, planID int64, input CarpoolListingInput) error {
	if actorID <= 0 || planID <= 0 || input.GroupID <= 0 || input.GeminiGroupID < 0 {
		return ErrCarpoolInvalidRelationship
	}
	input.BuyURL = strings.TrimSpace(input.BuyURL)
	if input.BuyURL != "" && !validCarpoolBuyURL(input.BuyURL) {
		return infraerrors.BadRequest("CARPOOL_SHOP_URL_INVALID", "Use a public HTTPS product URL without credentials")
	}
	return s.repo.SaveCarpoolListing(ctx, actorID, planID, input)
}

func voucherHash(raw string) string {
	digest := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(digest[:])
}

func (s *CarpoolService) IssueVouchers(ctx context.Context, actorID int64, input CarpoolVoucherInput) ([]string, error) {
	if actorID <= 0 || input.PlanID <= 0 || input.GroupID <= 0 || input.GeminiGroupID < 0 || input.Count < 1 || input.Count > 100 || input.ExpiresInDays < 0 || input.ExpiresInDays > 3650 {
		return nil, infraerrors.BadRequest("CARPOOL_VOUCHER_INPUT_INVALID", "Select a plan and group, 1 to 100 codes and a validity of 0 to 3650 days")
	}
	codes := make([]string, input.Count)
	digests := make([]domain.CarpoolVoucherDigest, input.Count)
	for i := range codes {
		var random [16]byte
		if _, err := rand.Read(random[:]); err != nil {
			return nil, err
		}
		value := strings.ToUpper(hex.EncodeToString(random[:]))
		digests[i] = domain.CarpoolVoucherDigest{Hash: voucherHash(value), Hint: value[len(value)-8:]}
		var formatted strings.Builder
		formatted.WriteString("ST")
		for j := 0; j < len(value); j += 4 {
			formatted.WriteByte('-')
			formatted.WriteString(value[j : j+4])
		}
		codes[i] = formatted.String()
	}
	if err := s.repo.IssueCarpoolVouchers(ctx, actorID, input, digests); err != nil {
		return nil, err
	}
	return codes, nil
}

func (s *CarpoolService) Vouchers(ctx context.Context, planID, beforeID int64) ([]domain.CarpoolVoucherRecord, error) {
	return s.repo.ListCarpoolVouchers(ctx, planID, beforeID)
}

func (s *CarpoolService) RevokeVoucher(ctx context.Context, actorID, id int64) error {
	if id <= 0 || actorID <= 0 {
		return ErrCarpoolInvalidRelationship
	}
	return s.repo.RevokeCarpoolVoucher(ctx, actorID, id)
}

func (s *CarpoolService) RedeemVoucher(ctx context.Context, userID int64, code string) (*domain.CarpoolVoucherResult, error) {
	if len(code) > 100 || userID <= 0 {
		return nil, ErrCarpoolVoucherInvalid
	}
	value, ok := strings.CutPrefix(strings.ToUpper(strings.TrimSpace(code)), "ST-")
	value = strings.ReplaceAll(value, "-", "")
	if !ok || len(value) != 32 {
		return nil, ErrCarpoolVoucherInvalid
	}
	if _, err := hex.DecodeString(value); err != nil {
		return nil, ErrCarpoolVoucherInvalid
	}
	result, err := s.repo.RedeemCarpoolVoucher(ctx, userID, voucherHash(value))
	if err != nil {
		return nil, err
	}
	if err = s.refreshMembershipAuth(ctx, userID); err != nil {
		return nil, err
	}
	return result, nil
}
