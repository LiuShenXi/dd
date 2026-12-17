//go:build unit

package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type carpoolScopePolicyFunc func(ctx context.Context, userID int64, platform string, defaultGemini, defaultDual int, apply func(context.Context, UserConcurrencyScope, int) error) error

func (f carpoolScopePolicyFunc) WithCarpoolConcurrencyLimit(ctx context.Context, userID int64, platform string, defaultGemini, defaultDual int, apply func(context.Context, UserConcurrencyScope, int) error) error {
	return f(ctx, userID, platform, defaultGemini, defaultDual, apply)
}

type multiScopeUnitCache struct {
	ConcurrencyCache
	mu           sync.Mutex
	active       map[UserConcurrencyScope]map[string]bool
	waiting      map[UserConcurrencyScope]map[string]bool
	failScopes   map[UserConcurrencyScope]bool
	queueFull    map[UserConcurrencyScope]bool
	legacyError  bool
	legacyActive int
	releases     map[UserConcurrencyScope]int
}

func newMultiScopeUnitCache() *multiScopeUnitCache {
	return &multiScopeUnitCache{
		active:     map[UserConcurrencyScope]map[string]bool{},
		waiting:    map[UserConcurrencyScope]map[string]bool{},
		failScopes: map[UserConcurrencyScope]bool{},
		queueFull:  map[UserConcurrencyScope]bool{},
		releases:   map[UserConcurrencyScope]int{},
	}
}

func (c *multiScopeUnitCache) activeMap(scope UserConcurrencyScope) map[string]bool {
	m := c.active[scope]
	if m == nil {
		m = map[string]bool{}
		c.active[scope] = m
	}
	return m
}

func (c *multiScopeUnitCache) waitingMap(scope UserConcurrencyScope) map[string]bool {
	m := c.waiting[scope]
	if m == nil {
		m = map[string]bool{}
		c.waiting[scope] = m
	}
	return m
}

func (c *multiScopeUnitCache) okResult() UserScopeResult {
	now := time.Now()
	return UserScopeResult{Status: UserScopeAcquired, ServerTime: now, ExpiresAt: now.Add(ClaudeConcurrencyLeaseTTL)}
}

func (c *multiScopeUnitCache) TryAcquireScope(_ context.Context, in UserScopeOperation) (UserScopeResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failScopes[in.Scope] {
		return UserScopeResult{}, errors.New("redis unavailable")
	}
	r := c.okResult()
	m := c.activeMap(in.Scope)
	if len(m) >= in.Limit {
		r.Status = UserScopeFull
	} else {
		m[in.MemberID] = true
	}
	r.Active = len(m)
	r.Waiting = len(c.waitingMap(in.Scope))
	return r, nil
}

func (c *multiScopeUnitCache) TryEnqueueScope(_ context.Context, in UserScopeOperation) (UserScopeResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failScopes[in.Scope] {
		return UserScopeResult{}, errors.New("redis unavailable")
	}
	r := c.okResult()
	w := c.waitingMap(in.Scope)
	if c.queueFull[in.Scope] || len(w) >= in.Limit {
		r.Status = UserScopeFull
	} else {
		w[in.MemberID] = true
	}
	r.Active = len(c.activeMap(in.Scope))
	r.Waiting = len(w)
	return r, nil
}

func (c *multiScopeUnitCache) PromoteScope(_ context.Context, in UserScopeOperation) (UserScopeResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failScopes[in.Scope] {
		return UserScopeResult{}, errors.New("redis unavailable")
	}
	r := c.okResult()
	a := c.activeMap(in.Scope)
	w := c.waitingMap(in.Scope)
	if !w[in.TicketID] {
		r.Status = UserScopeMissing
		return r, nil
	}
	if len(a) >= in.Limit {
		r.Status = UserScopeFull
	} else {
		delete(w, in.TicketID)
		a[in.MemberID] = true
	}
	r.Active = len(a)
	r.Waiting = len(w)
	return r, nil
}

func (c *multiScopeUnitCache) RenewScope(_ context.Context, in UserScopeOperation) (UserScopeResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failScopes[in.Scope] {
		return UserScopeResult{}, errors.New("redis unavailable")
	}
	return c.okResult(), nil
}

func (c *multiScopeUnitCache) ReleaseScope(_ context.Context, in UserScopeOperation) (UserScopeResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.activeMap(in.Scope), in.MemberID)
	delete(c.waitingMap(in.Scope), in.MemberID)
	c.releases[in.Scope]++
	return c.okResult(), nil
}

func (c *multiScopeUnitCache) GetScopeStats(_ context.Context, scope UserConcurrencyScope, _ int64) (UserScopeStats, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failScopes[scope] {
		return UserScopeStats{}, errors.New("scope stats unavailable")
	}
	return UserScopeStats{
		Active:  len(c.activeMap(scope)),
		Waiting: len(c.waitingMap(scope)),
	}, nil
}

func (c *multiScopeUnitCache) GetLegacyUserConcurrencyBounded(context.Context, int64) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.legacyError {
		return 0, errors.New("legacy unavailable")
	}
	return c.legacyActive, nil
}

func TestCarpoolConcurrencyFallbackWithoutDependenciesOrDual(t *testing.T) {
	var nilSvc *ConcurrencyService
	lease, useLegacy, err := nilSvc.AcquireCarpoolUserLease(context.Background(), 1, PlatformGemini, time.Second, nil)
	require.NoError(t, err)
	require.True(t, useLegacy)
	require.Nil(t, lease)

	// No policy configured -> graceful fallback to legacy.
	cache := newMultiScopeUnitCache()
	svc := NewConcurrencyService(cache)
	lease, useLegacy, err = svc.AcquireCarpoolUserLease(context.Background(), 1, PlatformGemini, time.Second, nil)
	require.NoError(t, err)
	require.True(t, useLegacy)
	require.Nil(t, lease)

	// OpenAI without active dual term -> policy returns UserConcurrencyLegacy -> fallback to legacy with 0 scoped Redis releases.
	svc.ConfigureCarpoolConcurrency(carpoolScopePolicyFunc(func(ctx context.Context, _ int64, platform string, defaultGemini, _ int, apply func(context.Context, UserConcurrencyScope, int) error) error {
		if platform == PlatformOpenAI {
			return apply(ctx, UserConcurrencyLegacy, 0)
		}
		return apply(ctx, UserConcurrencyGeminiCarpool, defaultGemini)
	}), 2, 3)

	lease, useLegacy, err = svc.AcquireCarpoolUserLease(context.Background(), 1, PlatformOpenAI, time.Second, nil)
	require.NoError(t, err)
	require.True(t, useLegacy)
	require.Nil(t, lease)
	cache.mu.Lock()
	require.Empty(t, cache.releases)
	cache.mu.Unlock()

	// Unsupported platform -> fallback to legacy.
	lease, useLegacy, err = svc.AcquireCarpoolUserLease(context.Background(), 1, PlatformAnthropic, time.Second, nil)
	require.NoError(t, err)
	require.True(t, useLegacy)
	require.Nil(t, lease)
}

func TestCarpoolConcurrencyGeminiPoolIsolatedAndPromotesWaiter(t *testing.T) {
	beforeMetrics := GetClaudeConcurrencyMetricsSnapshot().Operations
	cache := newMultiScopeUnitCache()
	svc := NewConcurrencyService(cache)
	svc.ConfigureCarpoolConcurrency(carpoolScopePolicyFunc(func(ctx context.Context, _ int64, _ string, defaultGemini, _ int, apply func(context.Context, UserConcurrencyScope, int) error) error {
		return apply(ctx, UserConcurrencyGeminiCarpool, defaultGemini)
	}), 2, 3)

	l1, useLegacy, err := svc.AcquireCarpoolUserLease(context.Background(), 42, PlatformGemini, time.Second, nil)
	require.NoError(t, err)
	require.False(t, useLegacy)
	require.NotNil(t, l1)

	l2, useLegacy, err := svc.AcquireCarpoolUserLease(context.Background(), 42, PlatformGemini, time.Second, nil)
	require.NoError(t, err)
	require.False(t, useLegacy)
	require.NotNil(t, l2)

	// Immediate timeout when pool is full.
	_, useLegacy, err = svc.AcquireCarpoolUserLease(context.Background(), 42, PlatformGemini, 0, nil)
	require.ErrorIs(t, err, ErrCarpoolConcurrencyWaitTimeout)
	require.False(t, useLegacy)

	// Queue full maps cleanly to ErrCarpoolConcurrencyQueueFull.
	cache.mu.Lock()
	cache.queueFull[UserConcurrencyGeminiCarpool] = true
	cache.mu.Unlock()
	_, useLegacy, err = svc.AcquireCarpoolUserLease(context.Background(), 42, PlatformGemini, time.Second, nil)
	require.ErrorIs(t, err, ErrCarpoolConcurrencyQueueFull)
	require.False(t, useLegacy)
	cache.mu.Lock()
	cache.queueFull[UserConcurrencyGeminiCarpool] = false
	cache.mu.Unlock()

	// Waiting request promotes as soon as l1 releases.
	var pinged atomic.Int32
	go func() {
		time.Sleep(60 * time.Millisecond)
		l1.Release()
	}()
	l3, useLegacy, err := svc.AcquireCarpoolUserLease(context.Background(), 42, PlatformGemini, 2*time.Second, func() error {
		pinged.Add(1)
		return nil
	})
	require.NoError(t, err)
	require.False(t, useLegacy)
	require.NotNil(t, l3)
	require.GreaterOrEqual(t, pinged.Load(), int32(1))

	l2.Release()
	l3.Release()

	cache.mu.Lock()
	require.Empty(t, cache.active[UserConcurrencyGeminiCarpool])
	require.Empty(t, cache.waiting[UserConcurrencyGeminiCarpool])
	cache.mu.Unlock()

	// Carpool scopes must not pollute Claude-only process metrics.
	require.Equal(t, beforeMetrics, GetClaudeConcurrencyMetricsSnapshot().Operations)
}

func TestCarpoolConcurrencyDualPoolSharedAcrossOpenAIAndGemini(t *testing.T) {
	cache := newMultiScopeUnitCache()
	svc := NewConcurrencyService(cache)
	svc.ConfigureCarpoolConcurrency(carpoolScopePolicyFunc(func(ctx context.Context, _ int64, _ string, _, defaultDual int, apply func(context.Context, UserConcurrencyScope, int) error) error {
		return apply(ctx, UserConcurrencyDualCarpool, defaultDual)
	}), 2, 3)

	// 2 OpenAI + 1 Gemini fill the shared dual pool of 3.
	o1, useLegacy, err := svc.AcquireCarpoolUserLease(context.Background(), 7, PlatformOpenAI, time.Second, nil)
	require.NoError(t, err)
	require.False(t, useLegacy)
	o2, useLegacy, err := svc.AcquireCarpoolUserLease(context.Background(), 7, PlatformOpenAI, time.Second, nil)
	require.NoError(t, err)
	require.False(t, useLegacy)
	g1, useLegacy, err := svc.AcquireCarpoolUserLease(context.Background(), 7, PlatformGemini, time.Second, nil)
	require.NoError(t, err)
	require.False(t, useLegacy)

	cache.mu.Lock()
	require.Len(t, cache.active[UserConcurrencyDualCarpool], 3)
	require.Empty(t, cache.active[UserConcurrencyGeminiCarpool])
	cache.mu.Unlock()

	// 4th request (Gemini) waits until one OpenAI lease releases, proving atomic cross-platform sharing.
	go func() {
		time.Sleep(60 * time.Millisecond)
		o1.Release()
	}()
	g2, useLegacy, err := svc.AcquireCarpoolUserLease(context.Background(), 7, PlatformGemini, 2*time.Second, nil)
	require.NoError(t, err)
	require.False(t, useLegacy)
	require.NotNil(t, g2)

	o2.Release()
	g1.Release()
	g2.Release()

	cache.mu.Lock()
	require.Empty(t, cache.active[UserConcurrencyDualCarpool])
	require.Empty(t, cache.waiting[UserConcurrencyDualCarpool])
	cache.mu.Unlock()
}

func TestCarpoolConcurrencyMidWaitFallbackToLegacyCleansWaitingTicket(t *testing.T) {
	cache := newMultiScopeUnitCache()
	cache.activeMap(UserConcurrencyDualCarpool)["other"] = true

	var calls atomic.Int32
	svc := NewConcurrencyService(cache)
	svc.ConfigureCarpoolConcurrency(carpoolScopePolicyFunc(func(ctx context.Context, _ int64, _ string, _, _ int, apply func(context.Context, UserConcurrencyScope, int) error) error {
		// 1st call: TryAcquire (full), 2nd call: TryEnqueue (enqueued), 3rd call: dual term terminated -> Legacy
		if calls.Add(1) >= 3 {
			return apply(ctx, UserConcurrencyLegacy, 0)
		}
		return apply(ctx, UserConcurrencyDualCarpool, 1)
	}), 2, 1)

	lease, useLegacy, err := svc.AcquireCarpoolUserLease(context.Background(), 7, PlatformOpenAI, 2*time.Second, nil)
	require.NoError(t, err)
	require.True(t, useLegacy)
	require.Nil(t, lease)

	cache.mu.Lock()
	require.Empty(t, cache.waiting[UserConcurrencyDualCarpool])
	require.Equal(t, map[string]bool{"other": true}, cache.active[UserConcurrencyDualCarpool])
	cache.mu.Unlock()
}

func TestCarpoolConcurrencyCommitFailureReclaimsConfirmedRedisLease(t *testing.T) {
	cache := newMultiScopeUnitCache()
	svc := NewConcurrencyService(cache)
	svc.ConfigureCarpoolConcurrency(carpoolScopePolicyFunc(func(ctx context.Context, _ int64, _ string, _, _ int, apply func(context.Context, UserConcurrencyScope, int) error) error {
		if err := apply(ctx, UserConcurrencyDualCarpool, 3); err != nil {
			return err
		}
		return errors.New("commit failed")
	}), 2, 3)

	_, useLegacy, err := svc.AcquireCarpoolUserLease(context.Background(), 7, PlatformOpenAI, time.Second, nil)
	require.ErrorIs(t, err, ErrCarpoolConcurrencyUnavailable)
	require.False(t, useLegacy)

	cache.mu.Lock()
	require.Empty(t, cache.active[UserConcurrencyDualCarpool])
	require.Equal(t, 1, cache.releases[UserConcurrencyDualCarpool])
	cache.mu.Unlock()
}

func TestConcurrencyProjectionAllFourScopesIndependent(t *testing.T) {
	cache := newMultiScopeUnitCache()
	cache.legacyActive = 4
	cache.activeMap(UserConcurrencyClaudeSubscription)["c1"] = true
	cache.activeMap(UserConcurrencyGeminiCarpool)["g1"] = true
	cache.waitingMap(UserConcurrencyGeminiCarpool)["gw1"] = true
	cache.activeMap(UserConcurrencyDualCarpool)["d1"] = true
	cache.activeMap(UserConcurrencyDualCarpool)["d2"] = true
	cache.waitingMap(UserConcurrencyDualCarpool)["dw1"] = true

	svc := NewConcurrencyService(cache)
	svc.ConfigureClaudeSubscriptionConcurrency(nil, 3)
	svc.ConfigureCarpoolConcurrency(nil, 2, 3)

	geminiOverride := 4
	u := &User{ID: 99, Concurrency: 5, GeminiCarpoolConcurrency: &geminiOverride}
	view := svc.ClaudeConcurrencyView(context.Background(), u)

	require.Equal(t, "available", view.LegacyConcurrencyStatus)
	require.Equal(t, 4, *view.LegacyCurrentConcurrency)

	require.Equal(t, "available", view.ClaudeConcurrencyStatus)
	require.Equal(t, 3, view.DefaultClaudeSubscriptionConcurrency)
	require.Equal(t, 3, *view.EffectiveClaudeSubscriptionConcurrency)
	require.Equal(t, 1, *view.ClaudeCurrentConcurrency)
	require.Equal(t, 0, *view.ClaudeWaitingCount)

	require.Equal(t, "available", view.GeminiConcurrencyStatus)
	require.Equal(t, 2, view.DefaultGeminiCarpoolConcurrency)
	require.Equal(t, 4, *view.EffectiveGeminiCarpoolConcurrency)
	require.Equal(t, 1, *view.GeminiCurrentConcurrency)
	require.Equal(t, 1, *view.GeminiWaitingCount)

	require.Equal(t, "available", view.DualConcurrencyStatus)
	require.Equal(t, 3, view.DefaultDualCarpoolConcurrency)
	require.Equal(t, 3, *view.EffectiveDualCarpoolConcurrency)
	require.Equal(t, 2, *view.DualCurrentConcurrency)
	require.Equal(t, 1, *view.DualWaitingCount)

	// Failing only Gemini Redis stats keeps Legacy, Claude, and Dual available.
	cache.failScopes[UserConcurrencyGeminiCarpool] = true
	view = svc.ClaudeConcurrencyView(context.Background(), u)
	require.Equal(t, "unavailable", view.GeminiConcurrencyStatus)
	require.Nil(t, view.GeminiCurrentConcurrency)
	require.Nil(t, view.GeminiWaitingCount)
	require.Equal(t, "available", view.DualConcurrencyStatus)
	require.Equal(t, "available", view.ClaudeConcurrencyStatus)
	require.Equal(t, "available", view.LegacyConcurrencyStatus)

	// Unconfigured Dual default (0) with nil override reports not_configured while others stay available.
	svc.ConfigureCarpoolConcurrency(nil, 2, 0)
	cache.failScopes[UserConcurrencyGeminiCarpool] = false
	view = svc.ClaudeConcurrencyView(context.Background(), u)
	require.Equal(t, "not_configured", view.DualConcurrencyStatus)
	require.Nil(t, view.EffectiveDualCarpoolConcurrency)
	require.Equal(t, "available", view.GeminiConcurrencyStatus)
}

func TestAdminUserCarpoolConcurrencyValidationAndCacheInvalidation(t *testing.T) {
	s := &adminServiceImpl{}
	for _, invalid := range []int{0, -1, MaxClaudeSubscriptionConcurrency + 1} {
		v := invalid
		_, err := s.CreateUser(context.Background(), &CreateUserInput{GeminiCarpoolConcurrency: &v})
		require.ErrorIs(t, err, ErrInvalidGeminiConcurrency)
		_, err = s.UpdateUser(context.Background(), 1, &UpdateUserInput{GeminiCarpoolConcurrency: &v})
		require.ErrorIs(t, err, ErrInvalidGeminiConcurrency)

		_, err = s.CreateUser(context.Background(), &CreateUserInput{DualCarpoolConcurrency: &v})
		require.ErrorIs(t, err, ErrInvalidDualConcurrency)
		_, err = s.UpdateUser(context.Background(), 1, &UpdateUserInput{DualCarpoolConcurrency: &v})
		require.ErrorIs(t, err, ErrInvalidDualConcurrency)
	}

	repo := &claudeUserUpdateRepo{user: User{ID: 7, Role: RoleUser, Status: StatusActive, Concurrency: 5}}
	invalidator := &authCacheInvalidatorStub{}
	adminSvc := &adminServiceImpl{userRepo: repo, authCacheInvalidator: invalidator}

	gem := 3
	dual := 4
	updated, err := adminSvc.UpdateUser(context.Background(), 7, &UpdateUserInput{
		ActorAdminID:             9,
		GeminiCarpoolConcurrency: &gem,
		DualCarpoolConcurrency:   &dual,
	})
	require.NoError(t, err)
	require.Equal(t, 5, updated.Concurrency)
	require.Equal(t, 3, *updated.GeminiCarpoolConcurrency)
	require.Equal(t, 4, *updated.DualCarpoolConcurrency)
	require.Equal(t, UserUpdateFields{GeminiCarpoolConcurrency: true, DualCarpoolConcurrency: true}, repo.fields[0])
	require.Equal(t, []int64{7}, invalidator.userIDs)

	// Auth snapshot roundtrip and stale v30 reload.
	apiSvc := &APIKeyService{}
	snap := apiSvc.snapshotFromAPIKey(context.Background(), &APIKey{ID: 1, UserID: 7, User: updated})
	require.Equal(t, apiKeyAuthSnapshotVersion, snap.Version)
	require.Equal(t, 3, *snap.User.GeminiCarpoolConcurrency)
	require.Equal(t, 4, *snap.User.DualCarpoolConcurrency)
	loaded := apiSvc.snapshotToAPIKey("k", snap)
	require.Equal(t, 3, *loaded.User.GeminiCarpoolConcurrency)
	require.Equal(t, 4, *loaded.User.DualCarpoolConcurrency)
	*snap.User.GeminiCarpoolConcurrency = 99
	*snap.User.DualCarpoolConcurrency = 99
	require.Equal(t, 3, *loaded.User.GeminiCarpoolConcurrency)
	require.Equal(t, 4, *loaded.User.DualCarpoolConcurrency)

	// Version 30 snapshot must be rejected so L1/L2 reload from DB with the new fields.
	reads := 0
	authRepo := &authRepoStub{getByKeyForAuth: func(context.Context, string) (*APIKey, error) {
		reads++
		g, d := 3, 4
		return &APIKey{ID: 4, UserID: 7, Status: StatusActive, User: &User{ID: 7, Status: StatusActive, Concurrency: 5, GeminiCarpoolConcurrency: &g, DualCarpoolConcurrency: &d}}, nil
	}}
	authCache := &claudeAuthMaterializedCache{entries: map[string]*APIKeyAuthCacheEntry{}}
	api := NewAPIKeyService(authRepo, nil, nil, nil, nil, authCache, &config.Config{APIKeyAuth: config.APIKeyAuthCacheConfig{L1Size: 1000, L1TTLSeconds: 60, L2TTLSeconds: 60}})
	t.Cleanup(api.authCacheL1.Close)
	cacheKey := api.authCacheKey("v30-key")
	authCache.entries[cacheKey] = &APIKeyAuthCacheEntry{Snapshot: &APIKeyAuthSnapshot{Version: 30, APIKeyID: 4, UserID: 7, User: APIKeyAuthUserSnapshot{ID: 7, Concurrency: 5}}}
	reloaded, err := api.GetByKey(context.Background(), "v30-key")
	require.NoError(t, err)
	require.Equal(t, 1, reads)
	require.Equal(t, 3, *reloaded.User.GeminiCarpoolConcurrency)
	require.Equal(t, 4, *reloaded.User.DualCarpoolConcurrency)
}
