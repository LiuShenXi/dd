package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func (r *carpoolShopRouteRepo) ProcurementSnapshot(ctx context.Context, groupID int64) (*service.ProcurementSnapshot, error) {
	r.calls = append(r.calls, "procurement")
	if _, bounded := ctx.Deadline(); !bounded {
		return nil, context.DeadlineExceeded
	}
	result := &service.ProcurementSnapshot{
		ProfileType: "gpt_carpool", GroupID: groupID, ActiveUsers: 12, PriceCNY: 350, WeeklyQuota: 500,
		BoostRatio: 0.1, Accounts: []service.ProcurementAccount{},
	}
	result.Hours[0] = service.ProcurementHour{Demand: 0.5, Concurrency: 0.25}
	return result, nil
}

func TestCarpoolProcurementAdminRoute(t *testing.T) {
	router, repo := newCarpoolShopRoutes()
	const path = "/api/v1/admin/carpool/procurement"
	for _, tc := range []struct {
		scope, role string
		status      int
	}{
		{"", "", http.StatusUnauthorized},
		{"", "user", http.StatusForbidden},
		{"?scope_id=2", "admin", http.StatusBadRequest},
		{"?scope_id=3", "admin", http.StatusBadRequest},
		{"?group_id=-5", "admin", http.StatusBadRequest},
		{"?group_id=n/a", "admin", http.StatusBadRequest},
	} {
		w := quotaRouteRequest(router, http.MethodGet, path+tc.scope, "", tc.role, "")
		require.Equal(t, tc.status, w.Code, w.Body.String())
	}
	require.Empty(t, repo.calls)

	w := quotaRouteRequest(router, http.MethodGet, path, "", "admin", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	require.Equal(t, []string{"procurement"}, repo.calls)
	var data map[string]any
	require.NoError(t, json.Unmarshal(quotaRouteData(t, w), &data))
	require.Equal(t, "gpt_carpool", data["profile_type"])
	require.Zero(t, data["group_id"])
	require.Equal(t, 12.0, data["active_users"])
	require.Equal(t, 350.0, data["price_cny"])
	require.Equal(t, 500.0, data["weekly_quota"])
	require.Equal(t, 0.1, data["boost_ratio"])
	require.Equal(t, []any{}, data["accounts"])
	require.Len(t, data["hours"], 672)
	require.Len(t, data["recent_hours"], 168)
	require.Equal(t, map[string]any{"demand": 0.5, "concurrency": 0.25}, data["hours"].([]any)[0])
	w = quotaRouteRequest(router, http.MethodGet, path+"?group_id=37", "", "admin", "")
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, json.Unmarshal(quotaRouteData(t, w), &data))
	require.Equal(t, 37.0, data["group_id"])
}
