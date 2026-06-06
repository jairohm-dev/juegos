package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"juegoimpostor.local/backend/internal/application/auth"
	"juegoimpostor.local/backend/internal/domain/device"
	"juegoimpostor.local/backend/internal/infrastructure/http/dto"
	"juegoimpostor.local/backend/internal/infrastructure/http/middleware"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
	"juegoimpostor.local/backend/internal/platform/validator"
)

type AuthHandler struct {
	svc *auth.Service
}

func NewAuthHandler(svc *auth.Service) *AuthHandler { return &AuthHandler{svc: svc} }

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req dto.RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	if err := validator.Struct(req); err != nil {
		middleware.WriteError(w, err)
		return
	}
	birth, err := time.Parse("2006-01-02", req.BirthDate)
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("birth_date must be YYYY-MM-DD"))
		return
	}
	u, err := h.svc.Register(r.Context(), auth.RegisterInput{
		Name:         req.Name,
		Email:        req.Email,
		Password:     req.Password,
		BirthDate:    birth,
		CountryCode:  req.CountryCode,
		CurrencyCode: req.CurrencyCode,
		AvatarURL:    req.AvatarURL,
		AvatarChar:   req.AvatarChar,
		AvatarBg:     req.AvatarBg,
		AvatarColor:  req.AvatarColor,
		LangCode:     req.LangCode,
	})
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, ToUserResponse(u))
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	if err := validator.Struct(req); err != nil {
		middleware.WriteError(w, err)
		return
	}
	_, _, tokens, err := h.svc.Login(r.Context(), auth.LoginInput{
		Email:       req.Email,
		Password:    req.Password,
		IP:          middleware.ClientIP(r),
		UserAgent:   r.UserAgent(),
		Platform:    device.Platform(req.Platform),
		DeviceName:  req.DeviceName,
		Fingerprint: req.Fingerprint,
	})
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, dto.TokenResponse{
		AccessToken:      tokens.AccessToken,
		RefreshToken:     tokens.RefreshToken,
		AccessExpiresAt:  tokens.AccessExpiresAt,
		RefreshExpiresAt: tokens.RefreshExpiresAt,
	})
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req dto.RefreshRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	if err := validator.Struct(req); err != nil {
		middleware.WriteError(w, err)
		return
	}
	tokens, err := h.svc.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, tokens)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	var req dto.RefreshRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.RefreshToken != "" {
		_ = h.svc.Logout(r.Context(), req.RefreshToken)
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}
