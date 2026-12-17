//go:build unit

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type carpoolProviderStub struct {
	acquire func(ctx context.Context, userID int64, platform string, waitTimeout time.Duration, onWaiting func() error) (*service.UserScopeLease, bool, error)
}

func (s carpoolProviderStub) AcquireCarpoolUserLease(ctx context.Context, userID int64, platform string, waitTimeout time.Duration, onWaiting func() error) (*service.UserScopeLease, bool, error) {
	return s.acquire(ctx, userID, platform, waitTimeout, onWaiting)
}

func TestCarpoolConcurrencyGatewayRoutingAndErrorMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)

	makeContext := func(key *service.APIKey) (*gin.Context, *httptest.ResponseRecorder) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		if key != nil {
			c.Set(string(middleware2.ContextKeyAPIKey), key)
		}
		return c, w
	}

	t.Run("gemini carpool acquires scoped lease and binds lease context", func(t *testing.T) {
		legacyCache := &helperConcurrencyCacheStub{userSeq: []bool{true}}
		helper := NewConcurrencyHelper(service.NewConcurrencyService(legacyCache), SSEPingFormatNone, 0)
		leaseCtx, leaseCancel := context.WithCancel(context.Background())
		defer leaseCancel()
		released := 0
		var gotPlatform string
		helper.carpoolConcurrency = carpoolProviderStub{
			acquire: func(_ context.Context, userID int64, platform string, _ time.Duration, _ func() error) (*service.UserScopeLease, bool, error) {
				require.Equal(t, int64(42), userID)
				gotPlatform = platform
				return service.NewUserScopeLease(leaseCtx, func() { released++ }), false, nil
			},
		}
		key := &service.APIKey{
			ID:     11,
			UserID: 42,
			Group:  &service.Group{ID: 5, Platform: service.PlatformGemini, SubscriptionType: service.SubscriptionTypeCarpool},
		}
		c, _ := makeContext(key)
		started := false
		release, err := helper.AcquireGatewayUserSlotWithWait(c, key, 42, 5, false, &started)
		require.NoError(t, err)
		require.Equal(t, service.PlatformGemini, gotPlatform)
		require.Equal(t, leaseCtx, c.Request.Context())
		require.Zero(t, legacyCache.userAcquireCalls)
		release()
		release()
		require.Equal(t, 1, released)
	})

	t.Run("openai carpool without dual falls back to legacy", func(t *testing.T) {
		legacyCache := &helperConcurrencyCacheStub{userSeq: []bool{true}}
		helper := NewConcurrencyHelper(service.NewConcurrencyService(legacyCache), SSEPingFormatNone, 0)
		helper.carpoolConcurrency = carpoolProviderStub{
			acquire: func(_ context.Context, _ int64, platform string, _ time.Duration, _ func() error) (*service.UserScopeLease, bool, error) {
				require.Equal(t, service.PlatformOpenAI, platform)
				return nil, true, nil
			},
		}
		key := &service.APIKey{
			ID:     12,
			UserID: 42,
			Group:  &service.Group{ID: 6, Platform: service.PlatformOpenAI, SubscriptionType: service.SubscriptionTypeCarpool},
		}
		c, _ := makeContext(key)
		started := false
		release, err := helper.AcquireCarpoolOrLegacyUserSlotWithWait(c, key, 42, 5, false, &started)
		require.NoError(t, err)
		require.Equal(t, 1, legacyCache.userAcquireCalls)
		release()
	})

	t.Run("queue full and timeout map to standard 429 concurrency errors for HTTP, WS, and Google", func(t *testing.T) {
		key := &service.APIKey{
			ID:     13,
			UserID: 42,
			Group:  &service.Group{ID: 7, Platform: service.PlatformOpenAI, SubscriptionType: service.SubscriptionTypeCarpool},
		}

		for _, tc := range []struct {
			name     string
			err      error
			wantCode string
		}{
			{name: "queue_full", err: service.ErrCarpoolConcurrencyQueueFull, wantCode: gatewayQueueFullCode},
			{name: "timeout", err: service.ErrCarpoolConcurrencyWaitTimeout, wantCode: gatewayConcurrencyLimitCode},
		} {
			t.Run(tc.name, func(t *testing.T) {
				helper := NewConcurrencyHelper(service.NewConcurrencyService(&helperConcurrencyCacheStub{userSeq: []bool{true}}), SSEPingFormatNone, 0)
				helper.carpoolConcurrency = carpoolProviderStub{
					acquire: func(context.Context, int64, string, time.Duration, func() error) (*service.UserScopeLease, bool, error) {
						return nil, false, tc.err
					},
				}

				c, w := makeContext(key)
				started := false
				_, err := helper.AcquireCarpoolOrLegacyUserSlotWithWait(c, key, 42, 5, false, &started)
				require.Error(t, err)
				status, errType, code, _ := concurrencyErrorResponse(err, "user")
				require.Equal(t, http.StatusTooManyRequests, status)
				require.Equal(t, "rate_limit_error", errType)
				require.Equal(t, tc.wantCode, code)

				// Google error helper also maps cleanly to 429.
				googleConcurrencyError(c, err, "user")
				require.Equal(t, http.StatusTooManyRequests, w.Code)

				// WS helper treats queue full / timeout as acquired=false, err=nil (TryAgainLater).
				openAIHandler := &OpenAIGatewayHandler{concurrencyHelper: helper}
				release, acquired, wsErr := openAIHandler.acquireOpenAIWSUserSlot(context.Background(), middleware2.AuthSubject{UserID: 42, Concurrency: 5}, key)
				require.NoError(t, wsErr)
				require.False(t, acquired)
				require.Nil(t, release)
			})
		}
	})

	t.Run("ws dual carpool acquires scoped lease without touching legacy", func(t *testing.T) {
		legacyCache := &helperConcurrencyCacheStub{userSeq: []bool{true}}
		helper := NewConcurrencyHelper(service.NewConcurrencyService(legacyCache), SSEPingFormatNone, 0)
		released := 0
		helper.carpoolConcurrency = carpoolProviderStub{
			acquire: func(_ context.Context, userID int64, platform string, timeout time.Duration, _ func() error) (*service.UserScopeLease, bool, error) {
				require.Equal(t, int64(42), userID)
				require.Equal(t, service.PlatformOpenAI, platform)
				require.Equal(t, openAIWSUserSlotWait, timeout)
				return service.NewUserScopeLease(context.Background(), func() { released++ }), false, nil
			},
		}
		key := &service.APIKey{
			ID:     14,
			UserID: 42,
			Group:  &service.Group{ID: 8, Platform: service.PlatformOpenAI, SubscriptionType: service.SubscriptionTypeCarpool},
		}
		openAIHandler := &OpenAIGatewayHandler{concurrencyHelper: helper}
		release, acquired, err := openAIHandler.acquireOpenAIWSUserSlot(context.Background(), middleware2.AuthSubject{UserID: 42, Concurrency: 5}, key)
		require.NoError(t, err)
		require.True(t, acquired)
		require.Zero(t, legacyCache.userAcquireCalls)
		release()
		require.Equal(t, 1, released)
	})

	t.Run("ordinary non-carpool group skips carpool provider", func(t *testing.T) {
		legacyCache := &helperConcurrencyCacheStub{userSeq: []bool{true}}
		helper := NewConcurrencyHelper(service.NewConcurrencyService(legacyCache), SSEPingFormatNone, 0)
		called := false
		helper.carpoolConcurrency = carpoolProviderStub{
			acquire: func(context.Context, int64, string, time.Duration, func() error) (*service.UserScopeLease, bool, error) {
				called = true
				return nil, false, nil
			},
		}
		key := &service.APIKey{
			ID:     15,
			UserID: 42,
			Group:  &service.Group{ID: 9, Platform: service.PlatformOpenAI, SubscriptionType: service.SubscriptionTypeStandard},
		}
		c, _ := makeContext(key)
		started := false
		release, err := helper.AcquireCarpoolOrLegacyUserSlotWithWait(c, key, 42, 5, false, &started)
		require.NoError(t, err)
		require.False(t, called)
		require.Equal(t, 1, legacyCache.userAcquireCalls)
		release()
	})
}
