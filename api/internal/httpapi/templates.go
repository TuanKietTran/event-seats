package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

func (h *handler) listTemplates(w http.ResponseWriter, r *http.Request) {
	templates, err := h.store.Templates(r.Context())
	if err != nil {
		writeStoreError(w, "list templates", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": templates})
}

func (h *handler) saveTemplate(w http.ResponseWriter, r *http.Request) {
	var t registration.Template
	if err := decodeJSON(r, &t); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	t.Key = chi.URLParam(r, "key")
	saved, err := h.store.SaveTemplate(r.Context(), t)
	if err != nil {
		writeStoreError(w, "save template", err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (h *handler) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	if err := h.store.DeleteTemplate(r.Context(), chi.URLParam(r, "key")); err != nil {
		writeStoreError(w, "delete template", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
