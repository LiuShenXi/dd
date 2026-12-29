//go:build unit

package routes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type pageSettingsRepo struct {
	service.SettingRepository
	values map[string]string
	err    error
}

func (r *pageSettingsRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	result := make(map[string]string)
	for _, key := range keys {
		if value, ok := r.values[key]; ok {
			result[key] = value
		}
	}
	return result, r.err
}

func (r *pageSettingsRepo) Set(_ context.Context, key, value string) error {
	r.values[key] = value
	return nil
}

type pageUsers struct{ service.UserRepository }

func (*pageUsers) GetByID(_ context.Context, id int64) (*service.User, error) {
	role := service.RoleUser
	if id == 1 {
		role = service.RoleAdmin
	}
	return &service.User{ID: id, Role: role, Status: service.StatusActive}, nil
}

func (*pageUsers) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) {
	return nil, nil
}

func TestPublicPagesPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &pageSettingsRepo{values: map[string]string{}}
	settings := service.NewSettingService(repo, nil)
	h := &handler.Handlers{
		Setting: handler.NewSettingHandler(settings, ""),
		Admin:   &handler.AdminHandlers{Setting: admin.NewSettingHandler(settings, nil, nil, nil, nil, nil, nil)},
	}
	cfg := &config.Config{JWT: config.JWTConfig{Secret: "test-secret", ExpireHour: 1}}
	auth := service.NewAuthService(nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
	users := service.NewUserService(&pageUsers{}, nil, nil, nil)
	token := func(id int64) string {
		user, err := users.GetByID(t.Context(), id)
		require.NoError(t, err)
		value, err := auth.GenerateToken(t.Context(), user)
		require.NoError(t, err)
		return value
	}
	editor, member := token(1), token(2)
	router := gin.New()
	v1 := router.Group("/api/v1")
	pass := func(c *gin.Context) { c.Next() }
	RegisterAuthRoutes(v1, h, pass, pass, nil, nil, nil)
	RegisterAdminRoutes(v1, h, middleware.NewAdminAuthMiddleware(auth, users, nil, nil), pass, pass, nil, nil)

	const public = "/api/v1/home/public-pages"
	const manage = "/api/v1/admin/settings/public-pages"
	request := func(method, url, token, body string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, status, rec.Code, rec.Body.String())
		if status == 200 {
			require.Contains(t, rec.Header().Get("Cache-Control"), "no-store")
		}
		return rec.Body.String()
	}
	const empty = `{"code":0,"message":"success","data":{"pages":[]}}`
	for _, method := range []string{"GET", "PUT"} {
		request(method, manage, "", "", 401)
		request(method, manage, member, "", 403)
	}
	for _, role := range []string{"", member, editor} {
		require.JSONEq(t, empty, request("GET", public+"?visible=false&admin=true", role, "", 200))
	}

	managed := func() map[string]service.ManagedPage {
		t.Helper()
		var response struct {
			Data struct{ Pages []service.ManagedPage }
		}
		require.NoError(t, json.Unmarshal([]byte(request("GET", manage, editor, "", 200)), &response))
		items := map[string]service.ManagedPage{}
		for _, item := range response.Data.Pages {
			items[item.Path] = item
		}
		require.Len(t, items, 15)
		return items
	}
	initial := managed()
	for _, page := range initial {
		require.False(t, page.Visible)
	}
	const draft = `{"path":"/guides/codex-pricing","kind":"index","title":"Review","description":"Private notes","sections":[{"heading":"Instructions","paragraphs":["First line\nSecond line"],"steps":["Step one"]}],"visible":false,"updated":"1900-01-01","related":["/about","https://evil.example"]}`
	request("PUT", manage, editor, draft, 200)
	require.JSONEq(t, empty, request("GET", public, "", "", 200))
	review := managed()["/guides/codex-pricing"]
	require.Equal(t, "Review", review.Title)
	require.Equal(t, "article", review.Kind)
	require.Equal(t, timezone.Now().Format(time.DateOnly), review.Updated)
	require.Equal(t, initial[review.Path].Related, review.Related)
	for _, bad := range []string{
		strings.Replace(draft, "false", "null", 1),
		strings.Replace(draft, `"visible":false,`, "", 1),
		strings.Replace(draft, review.Path, "/admin/settings", 1),
		strings.Replace(draft, "Review", strings.Repeat("a", 201), 1),
		strings.Replace(draft, "Instructions", " ", 1),
		strings.Replace(draft, "Step one", "", 1),
	} {
		request("PUT", manage, editor, bad, 400)
	}
	require.Equal(t, review, managed()[review.Path])

	// An individual article can be shared without publishing its index or siblings.
	request("PUT", manage, editor, strings.Replace(draft, "false", "true", 1), 200)
	body := request("GET", public, member, "", 200)
	require.Contains(t, body, "Review")
	require.Contains(t, body, "/plans/gpt-carpool")
	for _, hidden := range []string{"visible", "/pricing", "/guides/codex-weekly-quota", "evil.example", initial["/guides"].Title} {
		require.NotContains(t, body, hidden)
	}

	index := initial["/guides"]
	index.Visible = true
	payload, err := json.Marshal(index)
	require.NoError(t, err)
	request("PUT", manage, editor, string(payload), 200)
	require.Equal(t, index.Updated, managed()[index.Path].Updated)
	require.Contains(t, request("GET", public, "", "", 200), "Review")
	request("PUT", manage, editor, draft, 200)
	body = request("GET", public, "", "", 200)
	require.Contains(t, body, index.Title)
	require.NotContains(t, body, "Review")
	require.NotContains(t, body, "/guides/")

	repo.err = errors.New("offline")
	require.NotContains(t, request("GET", public, "", "", 500), index.Title)
	repo.err = nil
	for key := range repo.values {
		repo.values[key] = `{"visible":true}`
	}
	require.NotContains(t, request("GET", public, "", "", 500), index.Title)
}
