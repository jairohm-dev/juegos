package validator

import (
	"github.com/go-playground/validator/v10"

	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

var v = validator.New()

func Struct(s any) error {
	if err := v.Struct(s); err != nil {
		ve, ok := err.(validator.ValidationErrors)
		if !ok {
			return apperr.Invalid("invalid payload")
		}
		out := apperr.Invalid("validation failed")
		for _, fe := range ve {
			apperr.WithField(out, fe.Field(), fe.Tag())
		}
		return out
	}
	return nil
}
