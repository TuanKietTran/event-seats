// Package registration owns the registration state machine and the seat
// reservations around it.
package registration

import "time"

// Kind is the seat type of an event.
type Kind string

const (
	// KindSeated is the default: numbered seats in rows.
	KindSeated Kind = "seated"
	// KindGeneral is free seating: places, not numbered seats.
	KindGeneral Kind = "general"
)

// RowLabels picks how seat rows are named.
type RowLabels string

const (
	// RowLabelsLetters names rows A, B, C, ...
	RowLabelsLetters RowLabels = "letters"
	// RowLabelsNumbers names rows 1, 2, 3, ...
	RowLabelsNumbers RowLabels = "numbers"
)

// Seating defaults applied to a seated event that sends none.
const (
	DefaultSeatsPerRow = 8
	DefaultRowLabels   = RowLabelsLetters
	DefaultAisleAfter  = 0

	maxSeatsPerRow = 20
)

// Status is a registration state.
type Status string

const (
	Requested  Status = "requested"
	Confirmed  Status = "confirmed"
	Waitlisted Status = "waitlisted"
	Rejected   Status = "rejected"
	Cancelled  Status = "cancelled"
	Promoted   Status = "promoted"
)

// transitions is the single source of truth for allowed state changes.
//
//	promoted is transient: waitlisted -> promoted -> confirmed, where
//	confirmed means "won a seat freed by a cancellation".
var transitions = map[Status]map[Status]bool{
	Requested:  {Confirmed: true, Waitlisted: true, Rejected: true},
	Confirmed:  {Cancelled: true},
	Waitlisted: {Cancelled: true, Promoted: true},
	Promoted:   {Confirmed: true},
}

// CanTransition reports whether moving from one status to another is allowed.
func CanTransition(from, to Status) bool {
	return transitions[from][to]
}

// Registration is a person signed up for one event.
type Registration struct {
	ID               int64      `json:"id"`
	EventID          int64      `json:"event_id"`
	Name             string     `json:"name"`
	Email            string     `json:"email"`
	Status           Status     `json:"status"`
	Seat             *string    `json:"seat,omitempty"`
	WantedSeat       *string    `json:"wanted_seat,omitempty"` // the seat waited for, if any
	WaitlistPosition *int       `json:"waitlist_position,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	CancelledAt      *time.Time `json:"cancelled_at"`

	// Answers holds the picked options (or the text) per flow step key.
	Answers       Answers `json:"answers,omitempty"`
	PriceMinor    int64   `json:"price_minor"`
	DiscountMinor int64   `json:"discount_minor"`

	// AccessToken is returned once, by Signup, and never stored in the clear.
	AccessToken string `json:"access_token,omitempty"`
}

// PublicRegistration is all an anonymous visitor may learn about someone
// else's registration: that a seat is taken or a waitlist place is held. No
// name, email or id, so people cannot be identified or enumerated.
type PublicRegistration struct {
	Status           Status `json:"status"`
	WaitlistPosition *int   `json:"waitlist_position,omitempty"`

	// Name and Email are always empty. They exist only so browser tabs that
	// still run the web bundle from before the privacy change (it calls
	// name.trim()) keep rendering until they reload. They carry no data.
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Public reduces registrations to what anonymous callers may see: only
// active ones (confirmed, promoted, waitlisted), in the same order.
func Public(regs []Registration) []PublicRegistration {
	out := make([]PublicRegistration, 0, len(regs))
	for _, r := range regs {
		switch r.Status {
		case Confirmed, Promoted, Waitlisted:
			out = append(out, PublicRegistration{Status: r.Status, WaitlistPosition: r.WaitlistPosition})
		}
	}
	return out
}

// Event is a signup target with a seat budget.
type Event struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	StartsAt  time.Time `json:"starts_at"`
	Capacity  int       `json:"capacity"`
	CreatedAt time.Time `json:"created_at"`

	// Layout fields are null for a general event.
	Kind        Kind       `json:"kind"`
	SeatsPerRow *int       `json:"seats_per_row"`
	RowLabels   *RowLabels `json:"row_labels"`
	AisleAfter  *int       `json:"aisle_after"`

	// FlowSteps is the configurable booking flow shown between seat
	// picking and checkout. Empty for the plain cinema flow.
	FlowSteps []FlowStep `json:"flow_steps"`

	// Template is the scenario the event was created from; Rules are its own
	// copy of the booking rules.
	Template string `json:"template"`
	Rules    Rules  `json:"rules"`
	// Series and Venue group events: one film at many branches, one tour in
	// many cities.
	Series string `json:"series"`
	Venue  string `json:"venue"`
	// PriceMinor is the price of one place in minor units of Currency.
	PriceMinor int64  `json:"price_minor"`
	Currency   string `json:"currency"`
	// Bookings are taken from BookingOpensAt until BookingClosesAt; nil means
	// no limit on that side.
	BookingOpensAt  *time.Time `json:"booking_opens_at"`
	BookingClosesAt *time.Time `json:"booking_closes_at"`
	// Look is the key of the event's own look; empty follows the site.
	Look string `json:"look"`
}

// EventSummary adds live seat counts and past status to an Event.
type EventSummary struct {
	Event
	ConfirmedCount  int  `json:"confirmed_count"`
	WaitlistedCount int  `json:"waitlisted_count"`
	IsPast          bool `json:"is_past"`
}
