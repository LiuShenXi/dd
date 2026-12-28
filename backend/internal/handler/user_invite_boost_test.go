package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type inviteBoostHandlerSettings struct{ service.SettingRepository }

func (inviteBoostHandlerSettings) GetValue(context.Context, string) (string, error) {
	return "", service.ErrSettingNotFound
}

type inviteBoostHandlerRepo struct {
	service.AffiliateRepository
	card                                 service.InviteBoostCard
	listUserID, claimUserID, claimCardID int64
}

func (r *inviteBoostHandlerRepo) ListInviteBoosts(_ context.Context, userID int64) ([]service.InviteBoostCard, error) {
	r.listUserID = userID
	return []service.InviteBoostCard{r.card}, nil
}

func (r *inviteBoostHandlerRepo) ClaimInviteBoost(_ context.Context, userID, cardID int64) (*service.InviteBoostCard, error) {
	r.claimUserID, r.claimCardID = userID, cardID
	if cardID != r.card.ID {
		return nil, service.ErrInviteBoostUnavailable
	}
	claimed := r.card.CreatedAt.Add(time.Hour)
	r.card.ClaimedAt, r.card.Status = &claimed, "active"
	return &r.card, nil
}

func TestUserInviteBoostHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	created := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	repo := &inviteBoostHandlerRepo{card: service.InviteBoostCard{
		ID: 17, AmountUSD: 50, RemainingUSD: 50, Status: "available", GroupID: 11, GroupName: "体验卡",
		CreatedAt: created, ExpiresAt: created.AddDate(0, 0, 28),
	}}
	settings := service.NewSettingService(inviteBoostHandlerSettings{}, nil)
	h := &UserHandler{affiliateService: service.NewAffiliateService(repo, settings, nil, nil)}
	const path = "/api/v1/user/aff/boosts"
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if c.GetHeader("Authorization") != "" {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42})
		}
		c.Next()
	})
	r.GET(path, h.GetInviteBoosts)
	r.POST(path+"/:id/claim", h.ClaimInviteBoost)
	request := func(method, suffix string, authenticated bool, status int) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path+suffix+"?user_id=99&id=99", nil)
		if authenticated {
			req.Header.Set("Authorization", "Bearer test")
		}
		r.ServeHTTP(rec, req)
		require.Equal(t, status, rec.Code, "path %s, response %s", req.URL.Path, rec.Body.String())
		return rec
	}

	request(http.MethodGet, "", false, http.StatusUnauthorized)
	request(http.MethodPost, "/17/claim", false, http.StatusUnauthorized)
	for _, id := range []string{"bad", "0", "-1", "9223372036854775808"} {
		request(http.MethodPost, "/"+id+"/claim", true, http.StatusBadRequest)
	}
	require.Zero(t, repo.listUserID)
	require.Zero(t, repo.claimUserID)

	// 关闭新发放后，已获赠的卡仍可查看和领取。
	list := request(http.MethodGet, "", true, http.StatusOK)
	require.Equal(t, int64(42), repo.listUserID)
	require.Equal(t, "private, no-store", list.Header().Get("Cache-Control"))
	var detail struct {
		Data service.InviteBoostDetail `json:"data"`
	}
	require.NoError(t, json.Unmarshal(list.Body.Bytes(), &detail))
	require.False(t, detail.Data.Enabled)
	require.Equal(t, 30.0, detail.Data.TrialAmountUSD)
	require.Len(t, detail.Data.Cards, 1)
	require.Equal(t, 50.0, detail.Data.Cards[0].AmountUSD)
	require.Equal(t, "available", detail.Data.Cards[0].Status)

	claim := request(http.MethodPost, "/17/claim", true, http.StatusOK)
	require.Equal(t, int64(42), repo.claimUserID)
	require.Equal(t, int64(17), repo.claimCardID)
	require.NotContains(t, claim.Body.String(), "group_id")
	var result struct {
		Data service.InviteBoostCard `json:"data"`
	}
	require.NoError(t, json.Unmarshal(claim.Body.Bytes(), &result))
	require.Equal(t, "active", result.Data.Status)
	require.NotNil(t, result.Data.ClaimedAt)
	require.Equal(t, 50.0, result.Data.RemainingUSD)
	require.Equal(t, detail.Data.Cards[0].ExpiresAt, result.Data.ExpiresAt)

	unavailable := request(http.MethodPost, "/18/claim", true, http.StatusConflict)
	require.Contains(t, unavailable.Body.String(), "INVITE_BOOST_UNAVAILABLE")
}
