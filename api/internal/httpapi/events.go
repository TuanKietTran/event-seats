package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

func (h *handler) listEvents(w http.ResponseWriter, r *http.Request) {
	events, err := h.db(r).ListEvents(r.Context())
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

	Template        string              `json:"template"`
	Rules           *registration.Rules `json:"rules"`
	Series          string              `json:"series"`
	Venue           string              `json:"venue"`
	PriceMinor      int64               `json:"price_minor"`
	Currency        string              `json:"currency"`
	BookingOpensAt  *time.Time          `json:"booking_opens_at"`
	BookingClosesAt *time.Time          `json:"booking_closes_at"`
	Look            string              `json:"look"`
}

// createOptions maps the request fields onto the store options, leaving an
// omitted field nil so the store applies its own defaults.
func (r createEventRequest) createOptions() registration.CreateOptions {
	opts := registration.CreateOptions{
		Kind:        registration.Kind(r.Kind),
		SeatsPerRow: r.SeatsPerRow,
		AisleAfter:  r.AisleAfter,
		FlowSteps:   r.FlowSteps,

		Template:        r.Template,
		Rules:           r.Rules,
		Series:          r.Series,
		Venue:           r.Venue,
		PriceMinor:      r.PriceMinor,
		Currency:        r.Currency,
		BookingOpensAt:  r.BookingOpensAt,
		BookingClosesAt: r.BookingClosesAt,
		Look:            r.Look,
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
	ev, err := h.db(r).CreateEvent(r.Context(), req.Title, req.StartsAt, req.Capacity, opts)
	if err != nil {
		writeStoreError(w, "create event", err)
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

	Rules           *registration.Rules              `json:"rules"`
	Series          *string                          `json:"series"`
	Venue           *string                          `json:"venue"`
	PriceMinor      *int64                           `json:"price_minor"`
	Currency        *string                          `json:"currency"`
	BookingOpensAt  registration.Nullable[time.Time] `json:"booking_opens_at"`
	BookingClosesAt registration.Nullable[time.Time] `json:"booking_closes_at"`
	Look            *string                          `json:"look"`
}

func (r updateEventRequest) patch() registration.EventPatch {
	patch := registration.EventPatch{
		Title:       r.Title,
		StartsAt:    r.StartsAt,
		Capacity:    r.Capacity,
		SeatsPerRow: r.SeatsPerRow,
		AisleAfter:  r.AisleAfter,
		FlowSteps:   r.FlowSteps,

		Rules:           r.Rules,
		Series:          r.Series,
		Venue:           r.Venue,
		PriceMinor:      r.PriceMinor,
		Currency:        r.Currency,
		BookingOpensAt:  r.BookingOpensAt,
		BookingClosesAt: r.BookingClosesAt,
		Look:            r.Look,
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
	ev, err := h.db(r).UpdateEvent(r.Context(), eventID, patch)
	if err != nil {
		writeStoreError(w, "update event", err)
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

func (h *handler) getEvent(w http.ResponseWriter, r *http.Request) {
	eventID, ok := parseIDParam(w, r, "eventID")
	if !ok {
		return
	}
	ev, regs, err := h.db(r).EventDetail(r.Context(), eventID)
	if err != nil {
		writeStoreError(w, "get event", err)
		return
	}
	// Anonymous visitors only learn which seats and waitlist places are
	// taken: no names, emails or ids. Admins get everything.
	var visible any = registration.Public(regs)
	if h.isAdmin(r) {
		visible = regs
		// Names and emails: no cache may keep them, the service worker included.
		w.Header().Set("Cache-Control", "private, no-store")
	}
	// Seats only: which labels are taken, held or waited for, never by whom.
	seats := registration.SeatMap{}
	if ev.Kind == registration.KindSeated {
		seats, err = h.db(r).SeatAvailability(r.Context(), eventID)
		if err != nil {
			writeStoreError(w, "seat availability", err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"event":         ev,
		"registrations": visible,
		"held_seats":    append([]string{}, seats.Held...),
		"taken_seats":   append([]string{}, seats.Taken...),
		"seat_waits":    seats.Waiting,
	})
}
