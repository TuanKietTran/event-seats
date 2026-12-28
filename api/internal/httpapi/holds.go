package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// createHoldRequest is the seat pick.
type createHoldRequest struct {
	Seat string `json:"seat"`
}

// holdHandler locks a seat of a seated event for the caller.
func (h *handler) createHold(w http.ResponseWriter, r *http.Request) {
	eventID, ok := parseIDParam(w, r, "eventID")
	if !ok {
		return
	}
	var req createHoldRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	hold, err := h.store.CreateSeatHold(r.Context(), eventID, req.Seat)
	if err != nil {
		switch {
		case errors.Is(err, registration.ErrEventNotFound):
			writeError(w, http.StatusNotFound, "not_found", "event not found")
		case errors.Is(err, registration.ErrSeatTaken):
			writeError(w, http.StatusConflict, "seat_taken", "the seat is taken")
		case errors.Is(err, registration.ErrNoSeats):
			writeError(w, http.StatusConflict, "no_seats", "no seats are left")
		case errors.Is(err, registration.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		default:
			slog.Error("create seat hold", "event_id", eventID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal", "failed to create hold")
		}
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
		if errors.Is(err, registration.ErrHoldNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "hold not found")
			return
		}
		slog.Error("release seat hold", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "failed to release hold")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"released": seat})
}
