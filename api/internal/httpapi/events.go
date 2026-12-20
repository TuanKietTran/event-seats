package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

func (h *handler) listEvents(w http.ResponseWriter, r *http.Request) {
	events, err := h.store.ListEvents(r.Context())
	if err != nil {
		slog.Error("list events", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "failed to load events")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

type createEventRequest struct {
	Title       string                  `json:"title"`
	StartsAt    time.Time               `json:"starts_at"`
	Capacity    int                     `json:"capacity"`
	Kind        string                  `json:"kind"`
	SeatsPerRow *int                    `json:"seats_per_row"`
	RowLabels   *string                 `json:"row_labels"`
	AisleAfter  *int                    `json:"aisle_after"`
	FlowSteps   []registration.FlowStep `json:"flow_steps,omitempty"`
}

// createOptions maps the request fields onto the store options, leaving an
// omitted field nil so the store applies its own defaults.
func (r createEventRequest) createOptions() registration.CreateOptions {
	opts := registration.CreateOptions{
		Kind:        registration.Kind(r.Kind),
		SeatsPerRow: r.SeatsPerRow,
		AisleAfter:  r.AisleAfter,
	}
	if r.FlowSteps != nil {
		opts.FlowSteps = r.FlowSteps
	}
	if r.RowLabels != nil {
		label := registration.RowLabels(*r.RowLabels)
		opts.RowLabels = &label
	}
	return opts
}

func (h *handler) createEvent(w http.ResponseWriter, r *http.Request) {
	var req createEventRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	opts := req.createOptions()
	ev, err := h.store.CreateEvent(r.Context(), req.Title, req.StartsAt, req.Capacity, opts)
	if err != nil {
		if errors.Is(err, registration.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		slog.Error("create event", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "failed to create event")
		return
	}
	writeJSON(w, http.StatusCreated, ev)
}

// updateEventRequest is the organizer edit. `kind` is not a field on purpose:
// decodeJSON rejects it as an unknown field, so the event type cannot change.
type updateEventRequest struct {
	Title       *string                  `json:"title"`
	StartsAt    *time.Time               `json:"starts_at"`
	Capacity    *int                     `json:"capacity"`
	SeatsPerRow *int                     `json:"seats_per_row"`
	RowLabels   *string                  `json:"row_labels"`
	AisleAfter  *int                     `json:"aisle_after"`
	FlowSteps   *[]registration.FlowStep `json:"flow_steps"`
}

func (r updateEventRequest) patch() registration.EventPatch {
	patch := registration.EventPatch{
		Title:       r.Title,
		StartsAt:    r.StartsAt,
		Capacity:    r.Capacity,
		SeatsPerRow: r.SeatsPerRow,
		AisleAfter:  r.AisleAfter,
		FlowSteps:   r.FlowSteps,
	}
	if r.RowLabels != nil {
		label := registration.RowLabels(*r.RowLabels)
		patch.RowLabels = &label
	}
	return patch
}

func (h *handler) updateEvent(w http.ResponseWriter, r *http.Request) {
	eventID, ok := parseIDParam(w, r, "eventID")
	if !ok {
		return
	}
	var req updateEventRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	patch := req.patch()
	ev, err := h.store.UpdateEvent(r.Context(), eventID, patch)
	if err != nil {
		switch {
		case errors.Is(err, registration.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		case errors.Is(err, registration.ErrEventNotFound):
			writeError(w, http.StatusNotFound, "not_found", "event not found")
		case errors.Is(err, registration.ErrPastEvent):
			writeError(w, http.StatusConflict, "event_past", "event has already started")
		case errors.Is(err, registration.ErrCapacityBelowConfirmed):
			writeError(w, http.StatusConflict, "capacity_below_confirmed", err.Error())
		default:
			slog.Error("update event", "event_id", eventID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal", "failed to update event")
		}
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

func (h *handler) getEvent(w http.ResponseWriter, r *http.Request) {
	eventID, ok := parseIDParam(w, r, "eventID")
	if !ok {
		return
	}
	ev, regs, err := h.store.EventDetail(r.Context(), eventID)
	if err != nil {
		if errors.Is(err, registration.ErrEventNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "event not found")
			return
		}
		slog.Error("get event", "event_id", eventID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "failed to load event")
		return
	}
	// Anonymous visitors only learn which seats and waitlist places are
	// taken: no names, emails or ids. Admins get everything.
	var visible any = registration.Public(regs)
	if h.admin.isAdmin(r) {
		visible = regs
	}
	// Seats only: which labels are taken or actively held, never who.
	var held, taken []string
	if ev.Kind == registration.KindSeated {
		held, taken, err = h.store.SeatAvailability(r.Context(), eventID)
		if err != nil {
			slog.Error("seat availability", "event_id", eventID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal", "failed to load event")
			return
		}
	}
	if held == nil {
		held = []string{}
	}
	if taken == nil {
		taken = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"event":         ev,
		"registrations": visible,
		"held_seats":    held,
		"taken_seats":   taken,
	})
}
