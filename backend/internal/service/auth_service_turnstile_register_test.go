//go:build unit

package service

import (
	"context"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type turnstileVerifierSpy struct {
	called    int
	lastToken string
	result    *TurnstileVerifyResponse
	err       error
}

func (s *turnstileVerifierSpy) VerifyToken(_ context.Context, _ string, token, _ string) (*TurnstileVerifyResponse, error) {
	s.called++
	s.lastToken = token
	if s.err != nil {
		return nil, s.err
	}
	if s.result != nil {
		return s.result, nil
	}
	return &TurnstileVerifyResponse{Success: true}, nil
}

func newAuthServiceForRegisterTurnstileTest(settings map[string]string, verifier TurnstileVerifier) *AuthService {
	cfg := &config.Config{
		Server: config.ServerConfig{
			Mode: "release",
		},
		Turnstile: config.TurnstileConfig{
			Required: true,
		},
	}

	settingService := NewSettingService(&settingRepoStub{values: settings}, cfg)
	turnstileService := NewTurnstileService(settingService, verifier)

	return NewAuthService(
		nil, // entClient
		&userRepoStub{},
		nil, // redeemRepo
		nil, // refreshTokenCache
		cfg,
		settingService,
		nil, // emailService
		turnstileService,
		nil, // emailQueueService
		nil, // promoService
		nil, // defaultSubAssigner
		nil, // affiliateService
		nil, // userPlatformQuotaRepo
	)
}

func TestAuthService_VerifyTurnstileForRegister_SkipWhenEmailVerifyCodeProvided(t *testing.T) {
	verifier := &turnstileVerifierSpy{}
	service := newAuthServiceForRegisterTurnstileTest(map[string]string{
		SettingKeyEmailVerifyEnabled:  "true",
		SettingKeyTurnstileEnabled:    "true",
		SettingKeyTurnstileSecretKey:  "secret",
		SettingKeyRegistrationEnabled: "true",
	}, verifier)

	err := service.VerifyTurnstileForRegister(context.Background(), "", "127.0.0.1", "123456")
	require.NoError(t, err)
	require.Equal(t, 0, verifier.called)
}

func TestAuthService_VerifyTurnstileForRegister_RequireWhenVerifyCodeMissing(t *testing.T) {
	verifier := &turnstileVerifierSpy{}
	service := newAuthServiceForRegisterTurnstileTest(map[string]string{
		SettingKeyEmailVerifyEnabled: "true",
		SettingKeyTurnstileEnabled:   "true",
		SettingKeyTurnstileSecretKey: "secret",
	}, verifier)

	err := service.VerifyTurnstileForRegister(context.Background(), "", "127.0.0.1", "")
	require.ErrorIs(t, err, ErrTurnstileVerificationFailed)
}

func TestAuthService_VerifyTurnstileForRegister_NoSkipWhenEmailVerifyDisabled(t *testing.T) {
	verifier := &turnstileVerifierSpy{}
	service := newAuthServiceForRegisterTurnstileTest(map[string]string{
		SettingKeyEmailVerifyEnabled: "false",
		SettingKeyTurnstileEnabled:   "true",
		SettingKeyTurnstileSecretKey: "secret",
	}, verifier)

	err := service.VerifyTurnstileForRegister(context.Background(), "turnstile-token", "127.0.0.1", "123456")
	require.NoError(t, err)
	require.Equal(t, 1, verifier.called)
	require.Equal(t, "turnstile-token", verifier.lastToken)
}

func TestTurnstileBindsProofToSiteAndAction(t *testing.T) {
	for _, tc := range []struct {
		name, host, action string
		ok                 bool
	}{
		{"match", "EXAMPLE.org.", "register", true},
		{"wrong host", "login.example.org", "register", false},
		{"missing host", "", "register", false},
		{"wrong action", "example.org", "login", false},
		{"missing action", "example.org", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spy := &turnstileVerifierSpy{result: &TurnstileVerifyResponse{Success: true, Hostname: tc.host, Action: tc.action}}
			auth := newAuthServiceForRegisterTurnstileTest(map[string]string{
				SettingKeyTurnstileEnabled: "true", SettingKeyTurnstileSecretKey: "secret",
			}, spy)
			proof := CaptchaProof{TurnstileToken: "token", TurnstileAction: "register", TurnstileHostname: "example.org"}
			err := auth.VerifyCaptchaForRegister(context.Background(), proof, "", "")
			require.Equal(t, 1, spy.called)
			if tc.ok {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, ErrTurnstileVerificationFailed)
			}
		})
	}
}

func TestTurnstileRejectsInvalidLengthBeforeSiteverify(t *testing.T) {
	spy := &turnstileVerifierSpy{}
	verifier := NewTurnstileService(nil, spy)
	for _, token := range []string{"", "  ", strings.Repeat("a", 2049)} {
		require.ErrorIs(t, verifier.VerifyTokenWithSecret(context.Background(), "secret", token, ""), ErrTurnstileVerificationFailed)
	}
	require.Zero(t, spy.called)
	require.NoError(t, verifier.VerifyTokenWithSecret(context.Background(), "secret", strings.Repeat("a", 2048), ""))
	require.Equal(t, 1, spy.called)
}

func TestTurnstileKeyValidationRejectsProviderErrors(t *testing.T) {
	for _, tc := range []struct {
		code string
		err  error
	}{
		{"invalid-input-secret", ErrTurnstileInvalidSecretKey},
		{"internal-error", ErrServiceUnavailable},
		{"invalid-input-response", nil},
	} {
		spy := &turnstileVerifierSpy{result: &TurnstileVerifyResponse{ErrorCodes: []string{tc.code}}}
		require.ErrorIs(t, NewTurnstileService(nil, spy).ValidateSecretKey(context.Background(), "secret"), tc.err)
	}
}
