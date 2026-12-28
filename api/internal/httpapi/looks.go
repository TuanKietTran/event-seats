package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

func (h *handler) saveLook(w http.ResponseWriter, r *http.Request) {
	var look registration.Look
	if err := decodeJSON(r, &look); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	look.Key = chi.URLParam(r, "key")
	saved, err := h.db(r).SaveLook(r.Context(), look)
	if err != nil {
		writeStoreError(w, "save look", err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (h *handler) deleteLook(w http.ResponseWriter, r *http.Request) {
	if err := h.db(r).DeleteLook(r.Context(), chi.URLParam(r, "key")); err != nil {
		writeStoreError(w, "delete look", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setSiteLook chooses the look of the whole site.
func (h *handler) setSiteLook(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Look string `json:"look"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := h.db(r).SetSiteLook(r.Context(), req.Look); err != nil {
		writeStoreError(w, "set look", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
