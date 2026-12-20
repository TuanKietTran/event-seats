package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

type signupRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (h *handler) signup(w http.ResponseWriter, r *http.Request) {
	eventID, ok := parseIDParam(w, r, "eventID")
	if !ok {
		return
	}
	var req signupRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	reg, err := h.store.Signup(r.Context(), eventID, req.Name, req.Email)
	if err != nil {
		switch {
		case errors.Is(err, registration.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		case errors.Is(err, registration.ErrEventNotFound):
			writeError(w, http.StatusNotFound, "not_found", "event not found")
		case errors.Is(err, registration.ErrPastEvent):
			writeError(w, http.StatusUnprocessableEntity, "past_event", "event has already started")
		case errors.Is(err, registration.ErrDuplicateEmail):
			writeError(w, http.StatusConflict, "duplicate_email", "email already has an active registration for this event")
		default:
			slog.Error("signup", "event_id", eventID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal", "failed to sign up")
		}
		return
	}
	writeJSON(w, http.StatusCreated, reg)
}

func (h *handler) getRegistration(w http.ResponseWriter, r *http.Request) {
	regID, ok := parseIDParam(w, r, "registrationID")
	if !ok {
		return
	}
	var reg *registration.Registration
	var err error
	if h.admin.isAdmin(r) {
		reg, err = h.store.Registration(r.Context(), regID)
	} else {
		// Anonymous callers need the token issued at signup; anything else is
		// a plain 404 so ids cannot be probed.
		reg, err = h.store.RegistrationWithToken(r.Context(), regID, r.Header.Get("X-Registration-Token"))
	}
	if err != nil {
		if errors.Is(err, registration.ErrRegistrationNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "registration not found")
			return
		}
		slog.Error("get registration", "registration_id", regID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "failed to load registration")
		return
	}
	writeJSON(w, http.StatusOK, reg)
}

func (h *handler) cancelRegistration(w http.ResponseWriter, r *http.Request) {
	regID, ok := parseIDParam(w, r, "registrationID")
	if !ok {
		return
	}
	reg, _, err := h.store.Cancel(r.Context(), regID)
	if err != nil {
		switch {
		case errors.Is(err, registration.ErrRegistrationNotFound):
			writeError(w, http.StatusNotFound, "not_found", "registration not found")
		case errors.Is(err, registration.ErrInvalidTransition):
			writeError(w, http.StatusConflict, "invalid_transition", err.Error())
		default:
			slog.Error("cancel registration", "registration_id", regID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal", "failed to cancel registration")
		}
		return
	}
	writeJSON(w, http.StatusOK, reg)
}
