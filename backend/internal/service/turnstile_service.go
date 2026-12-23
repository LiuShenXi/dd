package service

import (
	"context"
	"fmt"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

var (
	ErrTurnstileVerificationFailed = infraerrors.BadRequest("TURNSTILE_VERIFICATION_FAILED", "turnstile verification failed")
	ErrTurnstileNotConfigured      = infraerrors.ServiceUnavailable("TURNSTILE_NOT_CONFIGURED", "turnstile not configured")
	ErrTurnstileInvalidSecretKey   = infraerrors.BadRequest("TURNSTILE_INVALID_SECRET_KEY", "invalid turnstile secret key")
)

// TurnstileVerifier 验证 Turnstile token 的接口
type TurnstileVerifier interface {
	VerifyToken(ctx context.Context, secretKey, token, remoteIP string) (*TurnstileVerifyResponse, error)
}

// TurnstileService Turnstile 验证服务
type TurnstileService struct {
	settingService *SettingService
	verifier       TurnstileVerifier
}

// TurnstileVerifyResponse Cloudflare Turnstile 验证响应
type TurnstileVerifyResponse struct {
	Success     bool     `json:"success"`
	ChallengeTS string   `json:"challenge_ts"`
	Hostname    string   `json:"hostname"`
	ErrorCodes  []string `json:"error-codes"`
	Action      string   `json:"action"`
	CData       string   `json:"cdata"`
}

// NewTurnstileService 创建 Turnstile 服务实例
func NewTurnstileService(settingService *SettingService, verifier TurnstileVerifier) *TurnstileService {
	return &TurnstileService{
		settingService: settingService,
		verifier:       verifier,
	}
}

// VerifyToken 验证 Turnstile token
func (s *TurnstileService) VerifyToken(ctx context.Context, token string, remoteIP string) error {
	// 检查是否启用 Turnstile
	if !s.settingService.IsTurnstileEnabled(ctx) {
		logger.LegacyPrintf("service.turnstile", "%s", "[Turnstile] Disabled, skipping verification")
		return nil
	}

	// 获取 Secret Key
	secretKey := s.settingService.GetTurnstileSecretKey(ctx)
	return s.VerifyTokenWithSecret(ctx, secretKey, token, remoteIP)
}

func (s *TurnstileService) VerifyTokenWithSecret(ctx context.Context, secretKey, token, remoteIP string) error {
	return s.verifyProof(ctx, secretKey, CaptchaProof{TurnstileToken: token}, remoteIP)
}

func (s *TurnstileService) verifyProof(ctx context.Context, secretKey string, proof CaptchaProof, remoteIP string) error {
	token := proof.TurnstileToken
	if secretKey == "" {
		logger.LegacyPrintf("service.turnstile", "%s", "[Turnstile] Secret key not configured")
		return ErrTurnstileNotConfigured
	}

	if len(token) > 2048 || strings.TrimSpace(token) == "" {
		return ErrTurnstileVerificationFailed
	}

	if s == nil || s.verifier == nil {
		return ErrTurnstileNotConfigured
	}
	result, err := s.verifier.VerifyToken(ctx, secretKey, token, remoteIP)
	if err != nil {
		logger.LegacyPrintf("service.turnstile", "[Turnstile] Request failed: %v", err)
		return fmt.Errorf("send request: %w", err)
	}

	if result == nil || !result.Success {
		return ErrTurnstileVerificationFailed
	}

	// HTTP authentication flows bind a single-use response to the site and operation that issued it.
	if proof.TurnstileAction != "" || proof.TurnstileHostname != "" {
		host := strings.TrimSuffix(proof.TurnstileHostname, ".")
		if host == "" || proof.TurnstileAction == "" || result.Action != proof.TurnstileAction ||
			!strings.EqualFold(strings.TrimSuffix(result.Hostname, "."), host) {
			return ErrTurnstileVerificationFailed
		}
	}
	return nil
}

// VerifySetup validates a challenge rendered with the proposed site key before saving either key.
func (s *TurnstileService) VerifySetup(ctx context.Context, secret, token, host string) error {
	return s.verifyProof(ctx, secret, CaptchaProof{TurnstileToken: token, TurnstileHostname: host, TurnstileAction: "configure"}, "")
}

// IsEnabled 检查 Turnstile 是否启用
func (s *TurnstileService) IsEnabled(ctx context.Context) bool {
	return s.settingService.IsTurnstileEnabled(ctx)
}

// ValidateSecretKey 验证 Turnstile Secret Key 是否有效
func (s *TurnstileService) ValidateSecretKey(ctx context.Context, secretKey string) error {
	if s == nil || s.verifier == nil || strings.TrimSpace(secretKey) == "" {
		return ErrTurnstileNotConfigured
	}
	// 发送一个测试token的验证请求来检查secret_key是否有效
	result, err := s.verifier.VerifyToken(ctx, secretKey, "test-validation", "")
	if err != nil {
		return fmt.Errorf("validate secret key: %w", err)
	}

	// Only an explicit rejection of the dummy response confirms the secret was accepted.
	if result == nil {
		return ErrServiceUnavailable
	}
	if result.Success {
		return nil
	}
	if len(result.ErrorCodes) == 1 && result.ErrorCodes[0] == "invalid-input-response" {
		return nil
	}
	for _, code := range result.ErrorCodes {
		if code == "invalid-input-secret" || code == "missing-input-secret" {
			return ErrTurnstileInvalidSecretKey
		}
	}
	return ErrServiceUnavailable
}
