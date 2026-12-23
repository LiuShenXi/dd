//go:build unit

package handler

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type interactionsHandlerUpstream struct {
	service.HTTPUpstream
	mu         sync.Mutex
	accountIDs []int64
	respBody   string
}

func (u *interactionsHandlerUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	if req.Body != nil {
		_, _ = io.ReadAll(req.Body)
	}
	u.mu.Lock()
	u.accountIDs = append(u.accountIDs, accountID)
	body := u.respBody
	u.mu.Unlock()
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}, nil
}

func (u *interactionsHandlerUpstream) calledAccounts() []int64 {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]int64(nil), u.accountIDs...)
}

func TestGeminiV1BetaInteractions_SkipsCodeAssistOAuthAndBills8K(t *testing.T) {
	env := newCachedBillingEnv(t, 500, 901, 902)
	env.group.AllowImageGeneration = true
	// Account 901 has higher priority (smaller Priority value) but is Code Assist OAuth (with project_id).
	env.accounts[901].Type = service.AccountTypeOAuth
	env.accounts[901].Priority = 0
	env.accounts[901].Credentials = map[string]any{"project_id": "code-assist-proj"}

	// Account 902 is a standard Gemini API Key account.
	env.accounts[902].Type = service.AccountTypeAPIKey
	env.accounts[902].Priority = 1
	env.accounts[902].Credentials = map[string]any{
		"api_key":  "gemini-key-902",
		"base_url": "https://generativelanguage.googleapis.com",
	}

	upstream := &interactionsHandlerUpstream{
		respBody: `{
			"id": "v1_int_sticky_902",
			"object": "interaction",
			"model": "gemini-nano-banana-3",
			"status": "completed",
			"outputs": [
				{"type": "image", "mime_type": "image/svg+xml", "data": "PHN2Zz48L3N2Zz4="},
				{"type": "image", "mime_type": "image/png", "data": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="}
			],
			"usage": {"total_input_tokens": 40, "total_output_tokens": 2500}
		}`,
	}
	env.h.geminiCompatService = service.NewGeminiMessagesCompatService(
		&cachedBillingAccountRepo{accounts: env.accounts},
		nil, nil, nil, nil, nil, upstream, nil, &config.Config{},
	)

	rec := env.serve(
		http.MethodPost,
		"/v1beta/interactions",
		`{"model":"models/gemini-nano-banana-3","input":"logo","response_format":{"type":"image","image_size":"8K"}}`,
		nil,
		env.h.GeminiV1BetaInteractions,
	)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, []int64{902}, upstream.calledAccounts(), "Code Assist OAuth account must be skipped without upstream call")

	totals := env.waitForUsage(t, 1)
	require.InDelta(t, 0.3402, totals[0], 1e-6, "SVG+PNG preview at 8K should bill 1 image at Nano Banana 3 8K default rate")
	logEntry := env.usage.first()
	require.Equal(t, 1, logEntry.ImageCount)
	require.NotNil(t, logEntry.ImageSize)
	require.Equal(t, service.ImageBillingSize8K, *logEntry.ImageSize)
}

func TestGeminiV1BetaInteractions_OnlyIncompatibleAccountsReturns400(t *testing.T) {
	env := newCachedBillingEnv(t, 500, 901)
	env.group.AllowImageGeneration = true
	env.accounts[901].Type = service.AccountTypeOAuth
	env.accounts[901].Credentials = map[string]any{"project_id": "code-assist-only"}

	upstream := &interactionsHandlerUpstream{respBody: `{}`}
	env.h.geminiCompatService = service.NewGeminiMessagesCompatService(
		&cachedBillingAccountRepo{accounts: env.accounts},
		nil, nil, nil, nil, nil, upstream, nil, &config.Config{},
	)

	rec := env.serve(
		http.MethodPost,
		"/v1beta/interactions",
		`{"model":"gemini-2.5-flash","input":"hello"}`,
		nil,
		env.h.GeminiV1BetaInteractions,
	)

	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "No compatible Gemini accounts available for Interactions API")
	require.Empty(t, upstream.calledAccounts())
}

func TestGeminiV1BetaInteractions_CarpoolAdmissionAndSettlement(t *testing.T) {
	for _, tc := range []struct {
		name         string
		reject       bool
		missingUsage bool
	}{
		{name: "admission denied", reject: true},
		{name: "known image usage"},
		{name: "missing usage requires reconciliation", missingUsage: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newCachedBillingEnv(t, 0, 902)
			env.group.SubscriptionType = service.SubscriptionTypeCarpool
			env.group.AllowImageGeneration = true
			admissions := &carpoolWSBillingStub{canonicalStart: time.Now().UTC()}
			if tc.reject {
				admissions.failAdmissionAt = 1
			}
			env.h.billingCacheService.SetCarpoolGatewayBilling(admissions)
			repo := &carpoolWSUsageBillingRepoStub{}
			cfg := &config.Config{}
			cfg.Default.RateMultiplier = 1
			scheduler := service.NewSchedulerSnapshotService(&fakeSchedulerCache{accounts: []*service.Account{env.accounts[902]}}, nil, nil, nil, nil)
			env.h.gatewayService = service.NewGatewayService(nil, &fakeGroupRepo{group: env.group}, env.usage, repo, nil, nil, nil, nil, cfg, scheduler, nil,
				service.NewBillingService(cfg, nil), nil, env.h.billingCacheService, nil, nil, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			released := 0
			env.h.concurrencyHelper.carpoolConcurrency = carpoolProviderStub{
				acquire: func(ctx context.Context, userID int64, platform string, _ time.Duration, _ func() error) (*service.UserScopeLease, bool, error) {
					require.Equal(t, env.apiKey.UserID, userID)
					require.Equal(t, service.PlatformGemini, platform)
					return service.NewUserScopeLease(ctx, func() { released++ }), false, nil
				},
			}
			body := `{"model":"gemini-nano-banana-3","input":"logo","response_format":{"type":"image","image_size":"8K"}}`
			upstream := &interactionsHandlerUpstream{respBody: `{"id":"int-1","status":"completed","outputs":[{"type":"image","mime_type":"image/png","data":"AQ=="}],"usage":{"total_input_tokens":40,"total_output_tokens":2500}}`}
			if tc.missingUsage {
				body = `{"model":"gemini-2.5-pro","input":"hello"}`
				upstream.respBody = `{"id":"int-2","status":"completed","outputs":[{"type":"text","text":"hello"}]}`
			}
			env.h.geminiCompatService = service.NewGeminiMessagesCompatService(&cachedBillingAccountRepo{accounts: env.accounts}, nil, nil, nil, nil, nil, upstream, nil, cfg)
			rec := env.serve(http.MethodPost, "/v1beta/interactions", body, nil, env.h.GeminiV1BetaInteractions)
			require.Equal(t, 1, released)
			calls, _, snapshots, persisted, marked, _ := admissions.state()
			require.Equal(t, 1, calls, rec.Body.String())
			commands := repo.appliedCommands()
			if tc.reject {
				require.GreaterOrEqual(t, rec.Code, 400, rec.Body.String())
				require.Empty(t, upstream.calledAccounts())
				require.Empty(t, commands)
				require.Empty(t, persisted)
				require.Empty(t, marked)
				return
			}
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Equal(t, []int64{902}, upstream.calledAccounts())
			require.Len(t, snapshots, 1)
			if tc.missingUsage {
				require.Empty(t, commands)
				require.Empty(t, persisted)
				require.Equal(t, snapshots, marked)
				return
			}
			require.Equal(t, snapshots, persisted)
			require.Empty(t, marked)
			require.Len(t, commands, 1)
			require.Equal(t, &snapshots[0], commands[0].CarpoolSnapshot)
			require.Zero(t, commands[0].BalanceCost)
			require.Zero(t, commands[0].SubscriptionCost)
			require.Equal(t, "0.34020000", commands[0].CarpoolCost.StringFixed(8))
		})
	}
}
