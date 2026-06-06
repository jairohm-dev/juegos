package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	walletapp "juegoimpostor.local/backend/internal/application/wallet"
	"juegoimpostor.local/backend/internal/infrastructure/http/dto"
	"juegoimpostor.local/backend/internal/infrastructure/http/middleware"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
	"juegoimpostor.local/backend/internal/platform/validator"
)

type WalletHandler struct{ svc *walletapp.Service }

func NewWalletHandler(svc *walletapp.Service) *WalletHandler { return &WalletHandler{svc: svc} }

func (h *WalletHandler) History(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	txs, err := h.svc.History(r.Context(), uid, limit, offset)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	out := make([]dto.WalletTxResponse, 0, len(txs))
	for _, t := range txs {
		out = append(out, ToWalletTx(t))
	}
	middleware.WriteJSON(w, http.StatusOK, out)
}

// Deposit es un endpoint de demostración — en producción debe ir contra un
// gateway de pagos con verificación de webhook.
func (h *WalletHandler) Deposit(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	var req dto.DepositRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	if err := validator.Struct(req); err != nil {
		middleware.WriteError(w, err)
		return
	}
	t, err := h.svc.Deposit(r.Context(), uid, req.Amount, req.Currency)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, ToWalletTx(t))
}
