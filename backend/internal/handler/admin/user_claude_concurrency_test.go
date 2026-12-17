//go:build unit

package admin

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestClaudeSubscriptionConcurrencyAdminInputPresenceAndRange(t *testing.T) {
	for _, raw := range []string{`{}`, `{"claude_subscription_concurrency":1}`, `{"claude_subscription_concurrency":2147483647}`} {
		var in UpdateUserRequest
		require.NoError(t, json.Unmarshal([]byte(raw), &in))
		var create CreateUserRequest
		require.NoError(t, json.Unmarshal([]byte(raw), &create))
		if raw == `{}` {
			require.Nil(t, in.ClaudeSubscriptionConcurrency.value)
		} else {
			require.NotNil(t, in.ClaudeSubscriptionConcurrency.value)
		}
	}
	for _, raw := range []string{`null`, `0`, `-1`, `1.5`, `"2"`, `true`, `2147483648`, `999999999999999999999999`} {
		t.Run(raw, func(t *testing.T) {
			payload := []byte(`{"claude_subscription_concurrency":` + raw + `}`)
			var in UpdateUserRequest
			require.ErrorIs(t, json.Unmarshal(payload, &in), service.ErrInvalidClaudeConcurrency)
			var create CreateUserRequest
			require.ErrorIs(t, json.Unmarshal(payload, &create), service.ErrInvalidClaudeConcurrency)
		})
	}
}

func TestCarpoolConcurrencyAdminInputPresenceAndRange(t *testing.T) {
	cases := []struct {
		field      string
		wantErr    error
		getUpdate  func(UpdateUserRequest) *int
		getCreate  func(CreateUserRequest) *int
	}{
		{
			field:     "gemini_carpool_concurrency",
			wantErr:   service.ErrInvalidGeminiConcurrency,
			getUpdate: func(r UpdateUserRequest) *int { return r.GeminiCarpoolConcurrency.value },
			getCreate: func(r CreateUserRequest) *int { return r.GeminiCarpoolConcurrency.value },
		},
		{
			field:     "dual_carpool_concurrency",
			wantErr:   service.ErrInvalidDualConcurrency,
			getUpdate: func(r UpdateUserRequest) *int { return r.DualCarpoolConcurrency.value },
			getCreate: func(r CreateUserRequest) *int { return r.DualCarpoolConcurrency.value },
		},
	}

	for _, tc := range cases {
		t.Run(tc.field, func(t *testing.T) {
			for _, raw := range []string{`{}`, `{"` + tc.field + `":1}`, `{"` + tc.field + `":2147483647}`} {
				var in UpdateUserRequest
				require.NoError(t, json.Unmarshal([]byte(raw), &in))
				var create CreateUserRequest
				require.NoError(t, json.Unmarshal([]byte(raw), &create))
				if raw == `{}` {
					require.Nil(t, tc.getUpdate(in))
					require.Nil(t, tc.getCreate(create))
				} else {
					require.NotNil(t, tc.getUpdate(in))
					require.NotNil(t, tc.getCreate(create))
				}
			}
			for _, raw := range []string{`null`, `0`, `-1`, `1.5`, `"2"`, `true`, `2147483648`, `999999999999999999999999`} {
				t.Run(raw, func(t *testing.T) {
					payload := []byte(`{"` + tc.field + `":` + raw + `}`)
					var in UpdateUserRequest
					require.ErrorIs(t, json.Unmarshal(payload, &in), tc.wantErr)
					var create CreateUserRequest
					require.ErrorIs(t, json.Unmarshal(payload, &create), tc.wantErr)
				})
			}
		})
	}
}
