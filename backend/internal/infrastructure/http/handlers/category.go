package handlers

import (
	"net/http"

	categoryapp "juegoimpostor.local/backend/internal/application/category"
	"juegoimpostor.local/backend/internal/infrastructure/http/dto"
	"juegoimpostor.local/backend/internal/infrastructure/http/middleware"
)

type CategoryHandler struct{ svc *categoryapp.Service }

func NewCategoryHandler(svc *categoryapp.Service) *CategoryHandler {
	return &CategoryHandler{svc: svc}
}

func (h *CategoryHandler) List(w http.ResponseWriter, r *http.Request) {
	cats, err := h.svc.ListWithSubcategories(r.Context())
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	out := make([]dto.CategoryResponse, 0, len(cats))
	for _, c := range cats {
		out = append(out, ToCategoryResponse(c))
	}
	middleware.WriteJSON(w, http.StatusOK, out)
}
