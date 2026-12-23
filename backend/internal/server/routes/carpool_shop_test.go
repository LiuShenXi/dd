package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const (
	adminShopPath = "/api/v1/admin/carpool/shop"
	userShopPath  = "/api/v1/user/carpool/shop"
	issueShopBody = `{"plan_id":17,"group_id":6,"gemini_group_id":8,"count":2,"expires_in_days":90}`
)

type carpoolShopRouteRepo struct {
	service.CarpoolRepositoryAPI
	calls                             []string
	actorID, userID, planID, beforeID int64
	revokedID, historyUserID          int64
	recent                            []domain.CarpoolRedemption
	listings                          []domain.CarpoolShopListing
	saved                             service.CarpoolListingInput
	issued                            service.CarpoolVoucherInput
	digests                           []domain.CarpoolVoucherDigest
	records                           []domain.CarpoolVoucherRecord
	redeemedHash                      string
	issueErr, redeemErr               error
}

func (r *carpoolShopRouteRepo) ListCarpoolShop(_ context.Context, userID int64) ([]domain.CarpoolShopListing, error) {
	r.calls = append(r.calls, "shop")
	r.userID = userID
	return r.listings, nil
}

func (r *carpoolShopRouteRepo) RecentCarpoolRedemptions(_ context.Context, userID int64) ([]domain.CarpoolRedemption, error) {
	r.historyUserID = userID
	return r.recent, nil
}

func (r *carpoolShopRouteRepo) SaveCarpoolListing(_ context.Context, actorID, planID int64, input service.CarpoolListingInput) error {
	r.calls = append(r.calls, "save")
	r.actorID, r.planID, r.saved = actorID, planID, input
	return nil
}

func (r *carpoolShopRouteRepo) IssueCarpoolVouchers(_ context.Context, actorID int64, input service.CarpoolVoucherInput, digests []domain.CarpoolVoucherDigest) error {
	r.calls = append(r.calls, "issue")
	r.actorID, r.issued, r.digests = actorID, input, digests
	return r.issueErr
}

func (r *carpoolShopRouteRepo) ListCarpoolVouchers(_ context.Context, planID, beforeID int64) ([]domain.CarpoolVoucherRecord, error) {
	r.calls = append(r.calls, "records")
	r.planID, r.beforeID = planID, beforeID
	return r.records, nil
}

func (r *carpoolShopRouteRepo) RevokeCarpoolVoucher(_ context.Context, actorID, id int64) error {
	r.calls = append(r.calls, "revoke")
	r.actorID, r.revokedID = actorID, id
	return nil
}

func (r *carpoolShopRouteRepo) RedeemCarpoolVoucher(_ context.Context, userID int64, hash string) (*domain.CarpoolVoucherResult, error) {
	r.calls = append(r.calls, "redeem")
	r.userID, r.redeemedHash = userID, hash
	if r.redeemErr != nil {
		return nil, r.redeemErr
	}
	start := time.Date(2026, 12, 23, 8, 15, 30, 0, time.UTC)
	return &domain.CarpoolVoucherResult{
		ScopeID: 3, PlanID: 17, TermID: 85, PlanName: "双拼", Renewed: true,
		StartsAt: start, ExpiresAt: start.AddDate(0, 0, 30),
	}, nil
}

func newCarpoolShopRoutes() (*gin.Engine, *carpoolShopRouteRepo) {
	gin.SetMode(gin.TestMode)
	repo := &carpoolShopRouteRepo{}
	svc := service.NewCarpoolService(repo)
	h := &handler.Handlers{
		Carpool: handler.NewCarpoolHandler(svc),
		Admin:   &handler.AdminHandlers{Carpool: adminhandler.NewCarpoolHandler(svc)},
	}
	auth := func(adminOnly bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			role := c.GetHeader("X-Test-Role")
			if role == "" {
				c.AbortWithStatus(http.StatusUnauthorized)
				return
			}
			if adminOnly && role != "admin" {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			id := int64(72)
			if role == "admin" {
				id = 42
			}
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
			c.Set(string(middleware.ContextKeyUserRole), role)
			c.Next()
		}
	}
	next := func(c *gin.Context) { c.Next() }
	router := gin.New()
	api := router.Group("/api/v1")
	RegisterAdminRoutes(api, h, middleware.AdminAuthMiddleware(auth(true)), next, next, nil, nil)
	RegisterUserRoutes(api, h, middleware.JWTAuthMiddleware(auth(false)), next, nil, nil)
	return router, repo
}

func TestCarpoolShopRoutePermissions(t *testing.T) {
	router, repo := newCarpoolShopRoutes()
	for _, tc := range []struct{ method, path, body string }{
		{"GET", adminShopPath, ""},
		{"PUT", adminShopPath + "/17", `{"group_id":6,"buy_url":""}`},
		{"POST", adminShopPath + "/codes", issueShopBody},
		{"GET", adminShopPath + "/codes", ""},
		{"DELETE", adminShopPath + "/codes/59", ""},
		{"GET", userShopPath, ""},
		{"POST", userShopPath + "/redeem", `{"code":"ST-0123456789ABCDEF0123456789ABCDEF"}`},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			w := quotaRouteRequest(router, tc.method, tc.path, tc.body, "", "")
			require.Equal(t, http.StatusUnauthorized, w.Code)
			if strings.HasPrefix(tc.path, adminShopPath) {
				w = quotaRouteRequest(router, tc.method, tc.path, tc.body, "user", "")
				require.Equal(t, http.StatusForbidden, w.Code)
			}
			require.Empty(t, repo.calls)
		})
	}
}

func TestCarpoolShopListingRoutes(t *testing.T) {
	router, repo := newCarpoolShopRoutes()
	const url = "https://shop.example/item/17?sku=dual"
	groups := domain.CarpoolShopGroups{GroupID: 6, GeminiGroupID: 8}
	w := quotaRouteRequest(router, "PUT", adminShopPath+"/17?actor_id=999", `{"group_id":6,"gemini_group_id":8,"buy_url":"  `+url+`  "}`, "admin", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"success":true}`, string(quotaRouteData(t, w)))
	require.EqualValues(t, 42, repo.actorID)
	require.EqualValues(t, 17, repo.planID)
	require.Equal(t, service.CarpoolListingInput{CarpoolShopGroups: groups, BuyURL: url}, repo.saved)

	item := domain.CarpoolShopItem{
		ScopeID: 3, PlanID: 17, Code: "dual", Name: "双拼", PriceCNY: "66.00",
		WeeklyQuotaUSD: "180", DurationDays: 30, BoostCount: 2, BuyURL: url,
	}
	repo.listings = []domain.CarpoolShopListing{
		{CarpoolShopItem: item, CarpoolShopGroups: groups},
		{CarpoolShopItem: domain.CarpoolShopItem{PlanID: 18, BuyURL: "https://shop.example/blocked", BlockedReason: "plan"}},
		{CarpoolShopItem: domain.CarpoolShopItem{PlanID: 19}},
		{CarpoolShopItem: domain.CarpoolShopItem{PlanID: 20, BuyURL: "http://shop.example/unsafe"}},
	}
	w = quotaRouteRequest(router, "GET", adminShopPath+"?user_id=999", "", "admin", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Zero(t, repo.userID)
	var admin struct{ Items []domain.CarpoolShopListing }
	require.NoError(t, json.Unmarshal(quotaRouteData(t, w), &admin))
	require.Equal(t, repo.listings, admin.Items)

	repo.recent = []domain.CarpoolRedemption{{CodeHint: "0000FFFF"}}
	w = quotaRouteRequest(router, "GET", userShopPath+"?user_id=999", "", "user", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.EqualValues(t, 72, repo.userID)
	require.EqualValues(t, 72, repo.historyUserID)
	require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
	data := quotaRouteData(t, w)
	require.Contains(t, string(data), "0000FFFF")
	require.NotContains(t, string(data), "group_id")
	require.NotContains(t, string(data), "shop.example/blocked")
	var user struct{ Items []domain.CarpoolShopItem }
	require.NoError(t, json.Unmarshal(data, &user))
	require.Equal(t, []domain.CarpoolShopItem{item, {PlanID: 18, BlockedReason: "plan"}}, user.Items)

	w = quotaRouteRequest(router, "PUT", adminShopPath+"/17", `{"group_id":6,"gemini_group_id":8,"buy_url":""}`, "admin", "")
	require.Equal(t, http.StatusOK, w.Code)
	require.Empty(t, repo.saved.BuyURL)
	repo.listings = nil
	repo.recent = []domain.CarpoolRedemption{}
	w = quotaRouteRequest(router, "GET", userShopPath, "", "user", "")
	require.JSONEq(t, `{"items":[],"recent":[]}`, string(quotaRouteData(t, w)))
}

func TestCarpoolShopIssueListRevokeAndRedeemRoutes(t *testing.T) {
	router, repo := newCarpoolShopRoutes()
	const codesPath = adminShopPath + "/codes"
	w := quotaRouteRequest(router, "POST", codesPath+"?actor_id=999", issueShopBody, "admin", "")
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	require.EqualValues(t, 42, repo.actorID)
	require.Equal(t, service.CarpoolVoucherInput{
		CarpoolShopGroups: domain.CarpoolShopGroups{GroupID: 6, GeminiGroupID: 8},
		PlanID:            17, Count: 2, ExpiresInDays: 90,
	}, repo.issued)
	var result struct{ Codes []string }
	require.NoError(t, json.Unmarshal(quotaRouteData(t, w), &result))
	require.Len(t, result.Codes, 2)
	require.Len(t, repo.digests, 2)
	require.NotEqual(t, result.Codes[0], result.Codes[1])
	for i, code := range result.Codes {
		require.Regexp(t, "^ST(-[0-9A-F]{4}){8}$", code)
		require.Regexp(t, "^[0-9a-f]{64}$", repo.digests[i].Hash)
		require.Equal(t, strings.ReplaceAll(code[len(code)-9:], "-", ""), repo.digests[i].Hint)
	}

	repo.records = []domain.CarpoolVoucherRecord{{ID: 59, PlanID: 17, CodeHint: repo.digests[0].Hint, Status: "unused"}}
	w = quotaRouteRequest(router, "GET", codesPath+"?plan_id=17&before_id=60", "", "admin", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.EqualValues(t, 17, repo.planID)
	require.EqualValues(t, 60, repo.beforeID)
	data := string(quotaRouteData(t, w))
	require.Contains(t, data, `"code_hint":"`+repo.digests[0].Hint+`"`)
	require.NotContains(t, data, result.Codes[0])
	require.NotContains(t, data, repo.digests[0].Hash)

	repo.actorID = 0
	w = quotaRouteRequest(router, "DELETE", codesPath+"/59?actor_id=999", "", "admin", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"success":true}`, string(quotaRouteData(t, w)))
	require.EqualValues(t, 42, repo.actorID)
	require.EqualValues(t, 59, repo.revokedID)

	body := `{"code":"  ` + strings.ToLower(result.Codes[1]) + `  ","user_id":999,"plan_id":1,"group_id":2}`
	w = quotaRouteRequest(router, "POST", userShopPath+"/redeem?user_id=999", body, "user", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.EqualValues(t, 72, repo.userID)
	require.Equal(t, repo.digests[1].Hash, repo.redeemedHash)
	require.JSONEq(t, `{"scope_id":3,"plan_id":17,"term_id":85,"plan_name":"双拼","renewed":true,
		"starts_at":"2026-12-23T08:15:30Z","expires_at":"2027-01-22T08:15:30Z"}`, string(quotaRouteData(t, w)))
	require.Equal(t, []string{"issue", "records", "revoke", "redeem"}, repo.calls)
}

func TestCarpoolShopRoutesRejectInvalidInput(t *testing.T) {
	router, repo := newCarpoolShopRoutes()
	const invalidURL = "CARPOOL_SHOP_URL_INVALID"
	const invalidIssue = "CARPOOL_VOUCHER_INPUT_INVALID"
	const invalidCode = "CARPOOL_VOUCHER_INVALID"
	for _, tc := range []struct{ name, method, path, body, reason string }{
		{"http", "PUT", "/17", `{"group_id":6,"buy_url":"http://shop.example/product"}`, invalidURL},
		{"credentials", "PUT", "/17", `{"group_id":6,"buy_url":"https://user:pass@shop.example/product"}`, invalidURL},
		{"token", "PUT", "/17", `{"group_id":6,"buy_url":"https://shop.example/product?Access_Token=x"}`, invalidURL},
		{"bad plan", "PUT", "/0", `{"group_id":6}`, ""},
		{"missing group", "POST", "/codes", `{"plan_id":17,"count":1}`, invalidIssue},
		{"zero", "POST", "/codes", `{"plan_id":17,"group_id":6,"count":0}`, invalidIssue},
		{"fraction", "POST", "/codes", `{"plan_id":17,"group_id":6,"count":1.5}`, ""},
		{"over limit", "POST", "/codes", `{"plan_id":17,"group_id":6,"count":101}`, invalidIssue},
		{"negative expiry", "POST", "/codes", `{"plan_id":17,"group_id":6,"count":1,"expires_in_days":-1}`, invalidIssue},
		{"long expiry", "POST", "/codes", `{"plan_id":17,"group_id":6,"count":1,"expires_in_days":3651}`, invalidIssue},
		{"bad filter", "GET", "/codes?plan_id=-1", "", ""},
		{"bad cursor", "GET", "/codes?before_id=x", "", ""},
		{"bad revoke id", "DELETE", "/codes/0", "", ""},
		{"missing", "POST", "/redeem", `{}`, invalidCode},
		{"ordinary code", "POST", "/redeem", `{"code":"0123456789ABCDEF0123456789ABCDEF"}`, invalidCode},
		{"non-hex", "POST", "/redeem", `{"code":"ST-0123456789ABCDEF0123456789ABCDEZ"}`, invalidCode},
		{"oversize", "POST", "/redeem", `{"code":"ST-` + strings.Repeat("a", 101) + `"}`, invalidCode},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, role := adminShopPath, "admin"
			if tc.path == "/redeem" {
				base, role = userShopPath, "user"
			}
			w := quotaRouteRequest(router, tc.method, base+tc.path, tc.body, role, "")
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			if tc.reason != "" {
				require.Contains(t, w.Body.String(), `"reason":"`+tc.reason+`"`)
			}
			require.Empty(t, repo.calls)
		})
	}
}

func TestCarpoolShopRouteServiceErrors(t *testing.T) {
	router, repo := newCarpoolShopRoutes()
	repo.issueErr = service.ErrCarpoolShopChanged
	w := quotaRouteRequest(router, "POST", adminShopPath+"/codes", issueShopBody, "admin", "")
	require.Equal(t, http.StatusConflict, w.Code)
	require.Contains(t, w.Body.String(), "CARPOOL_SHOP_CHANGED")
	require.NotContains(t, w.Body.String(), `"codes"`)

	const code = "ST-0123456789ABCDEF0123456789ABCDEF"
	for _, tc := range []struct {
		err    error
		status int
		reason string
	}{
		{service.ErrCarpoolVoucherInvalid, 400, "CARPOOL_VOUCHER_INVALID"},
		{service.ErrCarpoolInvalidRelationship, 403, "CARPOOL_RELATIONSHIP_INVALID"},
		{service.ErrCarpoolUnavailable, 403, "CARPOOL_UNAVAILABLE"},
		{service.ErrCarpoolOpeningBalance, 409, "CARPOOL_OPENING_BALANCE_REQUIRES_MIGRATION"},
		{service.ErrCarpoolOpeningKeyGroup, 409, "CARPOOL_OPENING_KEY_GROUP_CONFLICT"},
		{service.ErrCarpoolOverlap, 409, "CARPOOL_TERM_OVERLAP"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			repo.redeemErr = tc.err
			w := quotaRouteRequest(router, "POST", userShopPath+"/redeem", `{"code":"`+code+`"}`, "user", "")
			require.Equal(t, tc.status, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), `"reason":"`+tc.reason+`"`)
			require.NotContains(t, w.Body.String(), code)
			require.NotContains(t, w.Body.String(), repo.redeemedHash)
		})
	}
}
