package admin

import (
	"bytes"
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// A value receiver field distinguishes omission from explicit null. The latter
// is invalid: removing an override is not an implicit meaning of null.
type optionalClaudeConcurrency struct{ value *int }
type optionalGeminiConcurrency struct{ value *int }
type optionalDualConcurrency struct{ value *int }

func unmarshalOptionalPositiveConcurrency(raw []byte, invalidErr error) (*int, error) {
	var value int
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, invalidErr
	}
	if err := json.Unmarshal(raw, &value); err != nil || !service.ValidScopedConcurrency(value) {
		return nil, invalidErr
	}
	return &value, nil
}

func (v *optionalClaudeConcurrency) UnmarshalJSON(raw []byte) error {
	val, err := unmarshalOptionalPositiveConcurrency(raw, service.ErrInvalidClaudeConcurrency)
	if err != nil {
		return err
	}
	v.value = val
	return nil
}

func (v *optionalGeminiConcurrency) UnmarshalJSON(raw []byte) error {
	val, err := unmarshalOptionalPositiveConcurrency(raw, service.ErrInvalidGeminiConcurrency)
	if err != nil {
		return err
	}
	v.value = val
	return nil
}

func (v *optionalDualConcurrency) UnmarshalJSON(raw []byte) error {
	val, err := unmarshalOptionalPositiveConcurrency(raw, service.ErrInvalidDualConcurrency)
	if err != nil {
		return err
	}
	v.value = val
	return nil
}

func (h *UserHandler) claudeUserResponse(c *gin.Context, user *service.User) *dto.AdminUser {
	if user != nil {
		user.ClaudeConcurrencyView = h.concurrencyService.ClaudeConcurrencyView(c.Request.Context(), user)
	}
	return dto.UserFromServiceAdmin(user)
}
