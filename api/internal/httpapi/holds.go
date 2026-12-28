package httpapi

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

// createHoldRequest is the seat pick.
type createHoldRequest struct {
	Seat string `json:"seat"`
}

// createHold locks a seat of a seated event for the caller.
func (h *handler) createHold(w http.ResponseWriter, r *http.Request) {
	eventID, ok := parseIDParam(w, r, "eventID")
	if !ok {
		return
	}
	if !h.holdLimiter.allow(clientIP(r), time.Now()) {
		writeError(w, http.StatusTooManyRequests, "too_many_requests", "too many seat picks, try again in a minute")
		return
	}
	var req createHoldRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	hold, err := h.store.CreateSeatHold(r.Context(), eventID, req.Seat)
	if err != nil {
		writeStoreError(w, "create seat hold", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"hold_token": hold.HoldToken,
		"seat":       hold.Seat,
		"expires_at": hold.ExpiresAt,
	})
}

// releaseHold frees a seat hold identified by the token in the URL.
func (h *handler) releaseHold(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	if token == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "token is required")
		return
	}
	seat, err := h.store.ReleaseSeatHold(r.Context(), token)
	if err != nil {
		writeStoreError(w, "release seat hold", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"released": seat})
}
