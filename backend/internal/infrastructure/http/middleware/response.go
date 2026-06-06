package middleware

import (
	"encoding/json"
	"net/http"

	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

type ErrorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

func WriteError(w http.ResponseWriter, err error) {
	if ae, ok := apperr.As(err); ok {
		status := codeToStatus(ae.Code)
		WriteJSON(w, status, ErrorBody{Code: string(ae.Code), Message: ae.Message, Fields: ae.Fields})
		return
	}
	WriteJSON(w, http.StatusInternalServerError, ErrorBody{
		Code: string(apperr.CodeInternal), Message: "internal server error",
	})
}

func codeToStatus(c apperr.Code) int {
	switch c {
	case apperr.CodeInvalid:
		return http.StatusBadRequest
	case apperr.CodeNotFound:
		return http.StatusNotFound
	case apperr.CodeUnauthorized:
		return http.StatusUnauthorized
	case apperr.CodeForbidden:
		return http.StatusForbidden
	case apperr.CodeConflict:
		return http.StatusConflict
	case apperr.CodeRateLimited:
		return http.StatusTooManyRequests
	case apperr.CodeUnavailable:
		return http.StatusServiceUnavailable
	case apperr.CodePrecondition:
		return http.StatusPreconditionFailed
	case apperr.CodeInsufficient:
		return http.StatusPaymentRequired
	default:
		return http.StatusInternalServerError
	}
}
