package service

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/google/uuid"
)

const (
	ClaudeConcurrencyLeaseTTL         = 60 * time.Second
	ClaudeConcurrencyHeartbeat        = 15 * time.Second
	ClaudeConcurrencyOperationTimeout = 2 * time.Second
	claudeConcurrencySafetyMargin     = 5 * time.Second
)

func (s *ConcurrencyService) ConfigureClaudeSubscriptionConcurrency(policy ClaudeConcurrencyPolicyRepository, defaultLimit int) {
	s.claudePolicy = policy
	s.claudeDefault = defaultLimit
}

func (s *ConcurrencyService) ConfigureCarpoolConcurrency(policy CarpoolConcurrencyPolicyRepository, defaultGemini, defaultDual int) {
	if s == nil {
		return
	}
	s.carpoolPolicy = policy
	s.geminiDefault = defaultGemini
	s.dualDefault = defaultDual
}

func isCarpoolConcurrencyScope(scope UserConcurrencyScope) bool {
	switch scope {
	case UserConcurrencyGeminiCarpool, UserConcurrencyDualGPT, UserConcurrencyDualGemini, UserConcurrencyDualCarpool:
		return true
	default:
		return false
	}
}

func scopeUnavailableError(scope UserConcurrencyScope) error {
	if isCarpoolConcurrencyScope(scope) {
		return ErrCarpoolConcurrencyUnavailable
	}
	return ErrTermConcurrencyUnavailable
}

func (s *ConcurrencyService) CloseClaudeConcurrencyCache() error {
	if s != nil {
		if closer, ok := s.cache.(interface{ CloseScopeCache() error }); ok {
			return closer.CloseScopeCache()
		}
	}
	return nil
}

type userScopeKeeper struct {
	cache  UserScopedConcurrencyCache
	op     UserScopeOperation
	ctx    context.Context
	cancel context.CancelCauseFunc
	stop   chan struct{}
	done   chan struct{}
}

func userScopeRemaining(result UserScopeResult, started time.Time) time.Duration {
	// Redis and host wall clocks may differ. Only Redis's remaining duration
	// is transferred to a local monotonic deadline, minus observed operation time.
	return result.ExpiresAt.Sub(result.ServerTime) - time.Since(started) - claudeConcurrencySafetyMargin
}

func newUserScopeKeeper(parent context.Context, cache UserScopedConcurrencyCache, op UserScopeOperation, result UserScopeResult, started time.Time) (*userScopeKeeper, error) {
	remaining := userScopeRemaining(result, started)
	if remaining <= 0 {
		if !isCarpoolConcurrencyScope(op.Scope) {
			observeClaudeScopeOperation("safety_deadline", op.Kind, UserScopeResult{}, nil)
		}
		return nil, scopeUnavailableError(op.Scope)
	}
	ctx, cancel := context.WithCancelCause(parent)
	k := &userScopeKeeper{cache: cache, op: op, ctx: ctx, cancel: cancel, stop: make(chan struct{}), done: make(chan struct{})}
	go k.run(remaining)
	return k, nil
}

func (k *userScopeKeeper) run(remaining time.Duration) {
	defer close(k.done)
	ticker := time.NewTicker(ClaudeConcurrencyHeartbeat)
	defer ticker.Stop()
	deadline := time.NewTimer(remaining)
	defer deadline.Stop()
	isCarpool := isCarpoolConcurrencyScope(k.op.Scope)
	unavailErr := scopeUnavailableError(k.op.Scope)
	for {
		select {
		case <-k.stop:
			return
		case <-deadline.C:
			if !isCarpool {
				observeClaudeScopeOperation("safety_deadline", k.op.Kind, UserScopeResult{}, nil)
			}
			k.cancel(unavailErr)
			return
		case <-ticker.C:
			started := time.Now()
			ctx, cancel := context.WithTimeout(context.Background(), ClaudeConcurrencyOperationTimeout)
			result, err := k.cache.RenewScope(ctx, k.op)
			cancel()
			if !isCarpool {
				observeClaudeScopeOperation("renew", k.op.Kind, result, err)
			}
			if err != nil {
				continue
			}
			if result.Status != UserScopeAcquired {
				if !isCarpool {
					observeClaudeScopeOperation("lost_lease", k.op.Kind, result, nil)
				}
				k.cancel(unavailErr)
				return
			}
			remaining = userScopeRemaining(result, started)
			if remaining <= 0 {
				if !isCarpool {
					observeClaudeScopeOperation("safety_deadline", k.op.Kind, UserScopeResult{}, nil)
				}
				k.cancel(unavailErr)
				return
			}
			if !deadline.Stop() {
				select {
				case <-deadline.C:
				default:
				}
			}
			deadline.Reset(remaining)
		}
	}
}

func (k *userScopeKeeper) finish() { close(k.stop); <-k.done; k.cancel(nil) }

func releaseUserScope(cache UserScopedConcurrencyCache, op UserScopeOperation) {
	ctx, cancel := context.WithTimeout(context.Background(), ClaudeConcurrencyOperationTimeout)
	defer cancel()
	result, err := cache.ReleaseScope(ctx, op)
	if !isCarpoolConcurrencyScope(op.Scope) {
		observeClaudeScopeOperation("cleanup", op.Kind, result, err)
	}
	if err != nil {
		if isCarpoolConcurrencyScope(op.Scope) {
			logger.LegacyPrintf("service.concurrency", "Carpool scope cleanup remains unconfirmed scope=%s user_id=%d kind=%s error=%v", op.Scope, op.UserID, op.Kind, err)
		} else {
			logger.LegacyPrintf("service.concurrency", "Claude scope cleanup remains unconfirmed user_id=%d kind=%s error=%v", op.UserID, op.Kind, err)
		}
	}
}

func (s *ConcurrencyService) claudePolicyOperation(ctx context.Context, userID int64, apply func(context.Context, int) (UserScopeResult, error)) (UserScopeResult, time.Time, error) {
	started := time.Now()
	if s.claudePolicy == nil {
		return UserScopeResult{}, started, ErrTermConcurrencyUnavailable
	}
	opCtx, cancel := context.WithTimeout(ctx, ClaudeConcurrencyOperationTimeout)
	defer cancel()
	var result UserScopeResult
	err := s.claudePolicy.WithClaudeConcurrencyLimit(opCtx, userID, s.claudeDefault, func(inner context.Context, limit int) error {
		var err error
		result, err = apply(inner, limit)
		return err
	})
	if err != nil && !errors.Is(err, ErrTermConcurrencyNotConfigured) {
		err = ErrTermConcurrencyUnavailable.WithCause(err)
	}
	return result, started, err
}

func (s *ConcurrencyService) AcquireClaudeSubscriptionLease(parent context.Context, userID int64, waitTimeout time.Duration, onWaiting func() error) (lease *UserScopeLease, err error) {
	if s == nil || userID <= 0 {
		return nil, ErrTermConcurrencyUnavailable
	}
	cache, ok := s.cache.(UserScopedConcurrencyCache)
	if !ok {
		return nil, ErrTermConcurrencyUnavailable
	}
	ctx := parent
	active := UserScopeOperation{Scope: UserConcurrencyClaudeSubscription, UserID: userID, MemberID: uuid.NewString(), Kind: UserScopeActive, LeaseTTL: ClaudeConcurrencyLeaseTTL}
	waiting := UserScopeOperation{Scope: UserConcurrencyClaudeSubscription, UserID: userID, MemberID: uuid.NewString(), Kind: UserScopeWaiting, LeaseTTL: ClaudeConcurrencyLeaseTTL}
	defer func() {
		if err != nil {
			releaseUserScope(cache, waiting)
			releaseUserScope(cache, active)
		}
	}()
	result, started, err := s.claudePolicyOperation(ctx, userID, func(inner context.Context, limit int) (UserScopeResult, error) {
		op := active
		op.Limit = limit
		result, err := cache.TryAcquireScope(inner, op)
		observeClaudeScopeOperation("acquire", op.Kind, result, err)
		return result, err
	})
	if err != nil {
		return nil, err
	}
	finishActive := func(result UserScopeResult, started time.Time) (*UserScopeLease, error) {
		keeper, err := newUserScopeKeeper(parent, cache, active, result, started)
		if err != nil {
			return nil, err
		}
		return NewUserScopeLease(keeper.ctx, func() { keeper.finish(); releaseUserScope(cache, active) }), nil
	}
	if result.Status == UserScopeAcquired {
		return finishActive(result, started)
	}
	if result.Status != UserScopeFull {
		return nil, ErrTermConcurrencyUnavailable
	}
	if waitTimeout <= 0 {
		return nil, ErrTermConcurrencyWaitTimeout
	}
	waitCtx, cancel := context.WithTimeout(ctx, waitTimeout)
	defer cancel()
	result, started, err = s.claudePolicyOperation(waitCtx, userID, func(inner context.Context, limit int) (UserScopeResult, error) {
		op := waiting
		op.Limit = max(1, CalculateMaxWait(limit)-limit)
		result, err := cache.TryEnqueueScope(inner, op)
		observeClaudeScopeOperation("enqueue", op.Kind, result, err)
		return result, err
	})
	if err != nil {
		return nil, err
	}
	if result.Status == UserScopeFull {
		return nil, ErrTermConcurrencyQueueFull
	}
	if result.Status != UserScopeAcquired {
		return nil, ErrTermConcurrencyUnavailable
	}
	keeper, err := newUserScopeKeeper(waitCtx, cache, waiting, result, started)
	if err != nil {
		return nil, err
	}
	defer keeper.finish()
	defer releaseUserScope(cache, waiting)
	var lastPing time.Time
	for {
		if onWaiting != nil && time.Since(lastPing) >= ClaudeConcurrencyHeartbeat {
			if err = onWaiting(); err != nil {
				return nil, err
			}
			lastPing = time.Now()
		}
		timer := time.NewTimer(time.Duration(100+rand.IntN(150)) * time.Millisecond)
		select {
		case <-keeper.ctx.Done():
			timer.Stop()
			if parent.Err() != nil {
				return nil, parent.Err()
			}
			if waitCtx.Err() != nil {
				return nil, ErrTermConcurrencyWaitTimeout
			}
			return nil, ErrTermConcurrencyUnavailable
		case <-timer.C:
		}
		result, started, err = s.claudePolicyOperation(waitCtx, userID, func(inner context.Context, limit int) (UserScopeResult, error) {
			op := active
			op.TicketID = waiting.MemberID
			op.Limit = limit
			result, err := cache.PromoteScope(inner, op)
			observeClaudeScopeOperation("promote", op.Kind, result, err)
			return result, err
		})
		if err != nil {
			if parent.Err() != nil {
				return nil, parent.Err()
			}
			if waitCtx.Err() != nil {
				return nil, ErrTermConcurrencyWaitTimeout
			}
			return nil, err
		}
		if result.Status == UserScopeAcquired {
			return finishActive(result, started)
		}
		if result.Status != UserScopeFull {
			return nil, ErrTermConcurrencyUnavailable
		}
	}
}

func (s *ConcurrencyService) carpoolPolicyOperation(
	ctx context.Context,
	userID int64,
	platform string,
	apply func(context.Context, UserConcurrencyScope, int) (UserScopeResult, error),
) (UserConcurrencyScope, UserScopeResult, time.Time, error) {
	started := time.Now()
	if s.carpoolPolicy == nil {
		return UserConcurrencyLegacy, UserScopeResult{}, started, nil
	}
	opCtx, cancel := context.WithTimeout(ctx, ClaudeConcurrencyOperationTimeout)
	defer cancel()
	var resolvedScope UserConcurrencyScope
	var result UserScopeResult
	err := s.carpoolPolicy.WithCarpoolConcurrencyLimit(opCtx, userID, platform, s.geminiDefault, s.dualDefault, func(inner context.Context, scope UserConcurrencyScope, limit int) error {
		resolvedScope = scope
		if scope == UserConcurrencyLegacy {
			return nil
		}
		var applyErr error
		result, applyErr = apply(inner, scope, limit)
		return applyErr
	})
	if err != nil {
		if errors.Is(err, context.Canceled) && ctx.Err() != nil {
			return resolvedScope, result, started, ctx.Err()
		}
		err = ErrCarpoolConcurrencyUnavailable.WithCause(err)
	}
	return resolvedScope, result, started, err
}

// AcquireCarpoolUserLease resolves and acquires a scoped lease for GPT or Gemini carpool requests.
// When policy or scoped cache is unavailable, or when a GPT request has no active dual carpool term,
// it returns useLegacy=true so the caller falls back to the legacy user concurrency pool.
func (s *ConcurrencyService) AcquireCarpoolUserLease(
	parent context.Context,
	userID int64,
	platform string,
	waitTimeout time.Duration,
	onWaiting func() error,
) (lease *UserScopeLease, useLegacy bool, err error) {
	if s == nil || userID <= 0 || s.carpoolPolicy == nil {
		return nil, true, nil
	}
	if platform != PlatformOpenAI && platform != PlatformGemini {
		return nil, true, nil
	}
	cache, ok := s.cache.(UserScopedConcurrencyCache)
	if !ok {
		return nil, true, nil
	}
	ctx := parent
	active := UserScopeOperation{UserID: userID, MemberID: uuid.NewString(), Kind: UserScopeActive, LeaseTTL: ClaudeConcurrencyLeaseTTL}
	waiting := UserScopeOperation{UserID: userID, MemberID: uuid.NewString(), Kind: UserScopeWaiting, LeaseTTL: ClaudeConcurrencyLeaseTTL}
	var activeScope UserConcurrencyScope
	var waitingScope UserConcurrencyScope
	waitingDeferred := false
	defer func() {
		if err != nil {
			if !waitingDeferred && isCarpoolConcurrencyScope(waitingScope) {
				w := waiting
				w.Scope = waitingScope
				releaseUserScope(cache, w)
			}
			if isCarpoolConcurrencyScope(activeScope) {
				a := active
				a.Scope = activeScope
				releaseUserScope(cache, a)
			}
		}
	}()

	resolvedScope, result, started, err := s.carpoolPolicyOperation(ctx, userID, platform, func(inner context.Context, scope UserConcurrencyScope, limit int) (UserScopeResult, error) {
		activeScope = scope
		op := active
		op.Scope = scope
		op.Limit = limit
		return cache.TryAcquireScope(inner, op)
	})
	if err != nil {
		return nil, false, err
	}
	if resolvedScope == UserConcurrencyLegacy {
		return nil, true, nil
	}
	finishActive := func(scope UserConcurrencyScope, result UserScopeResult, started time.Time) (*UserScopeLease, bool, error) {
		a := active
		a.Scope = scope
		keeper, err := newUserScopeKeeper(parent, cache, a, result, started)
		if err != nil {
			return nil, false, err
		}
		return NewUserScopeLease(keeper.ctx, func() {
			keeper.finish()
			releaseUserScope(cache, a)
		}), false, nil
	}
	if result.Status == UserScopeAcquired {
		return finishActive(resolvedScope, result, started)
	}
	if result.Status != UserScopeFull {
		return nil, false, ErrCarpoolConcurrencyUnavailable
	}
	if waitTimeout <= 0 {
		return nil, false, ErrCarpoolConcurrencyWaitTimeout
	}
	waitCtx, cancel := context.WithTimeout(ctx, waitTimeout)
	defer cancel()

	resolvedScope, result, started, err = s.carpoolPolicyOperation(waitCtx, userID, platform, func(inner context.Context, scope UserConcurrencyScope, limit int) (UserScopeResult, error) {
		waitingScope = scope
		op := waiting
		op.Scope = scope
		op.Limit = max(1, CalculateMaxWait(limit)-limit)
		return cache.TryEnqueueScope(inner, op)
	})
	if err != nil {
		if parent.Err() != nil {
			return nil, false, parent.Err()
		}
		if waitCtx.Err() != nil {
			return nil, false, ErrCarpoolConcurrencyWaitTimeout
		}
		return nil, false, err
	}
	if resolvedScope == UserConcurrencyLegacy {
		return nil, true, nil
	}
	if result.Status == UserScopeFull {
		return nil, false, ErrCarpoolConcurrencyQueueFull
	}
	if result.Status != UserScopeAcquired {
		return nil, false, ErrCarpoolConcurrencyUnavailable
	}
	waitingOp := waiting
	waitingOp.Scope = waitingScope
	keeper, err := newUserScopeKeeper(waitCtx, cache, waitingOp, result, started)
	if err != nil {
		return nil, false, err
	}
	waitingDeferred = true
	defer keeper.finish()
	defer releaseUserScope(cache, waitingOp)

	var lastPing time.Time
	for {
		if onWaiting != nil && time.Since(lastPing) >= ClaudeConcurrencyHeartbeat {
			if err = onWaiting(); err != nil {
				return nil, false, err
			}
			lastPing = time.Now()
		}
		timer := time.NewTimer(time.Duration(100+rand.IntN(150)) * time.Millisecond)
		select {
		case <-keeper.ctx.Done():
			timer.Stop()
			if parent.Err() != nil {
				return nil, false, parent.Err()
			}
			if waitCtx.Err() != nil {
				return nil, false, ErrCarpoolConcurrencyWaitTimeout
			}
			return nil, false, ErrCarpoolConcurrencyUnavailable
		case <-timer.C:
		}
		resolvedScope, result, started, err = s.carpoolPolicyOperation(waitCtx, userID, platform, func(inner context.Context, scope UserConcurrencyScope, limit int) (UserScopeResult, error) {
			activeScope = scope
			op := active
			op.Scope = scope
			op.Limit = limit
			if scope == waitingScope {
				op.TicketID = waiting.MemberID
				return cache.PromoteScope(inner, op)
			}
			return cache.TryAcquireScope(inner, op)
		})
		if err != nil {
			if parent.Err() != nil {
				return nil, false, parent.Err()
			}
			if waitCtx.Err() != nil {
				return nil, false, ErrCarpoolConcurrencyWaitTimeout
			}
			return nil, false, err
		}
		if resolvedScope == UserConcurrencyLegacy {
			return nil, true, nil
		}
		if result.Status == UserScopeAcquired {
			return finishActive(resolvedScope, result, started)
		}
		if result.Status != UserScopeFull {
			return nil, false, ErrCarpoolConcurrencyUnavailable
		}
	}
}
