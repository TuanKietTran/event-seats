package registration

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// SeatChoice says who picks the seat of a seated event.
type SeatChoice string

const (
	// SeatPick lets the booker pick a seat and hold it during checkout.
	SeatPick SeatChoice = "pick"
	// SeatAssigned gives out the first free seat.
	SeatAssigned SeatChoice = "assigned"
)

// Conflict says who gets a place that more than one person wants. Every rule is
// first come, first served; they differ in which line counts.
type Conflict string

const (
	// ConflictSeatLine gives a freed seat to the first person waiting for
	// that very seat, then to the first person waiting for any seat.
	ConflictSeatLine Conflict = "seat_line"
	// ConflictEventLine gives any freed place to whoever joined the event's
	// waitlist first, whichever seat they asked for.
	ConflictEventLine Conflict = "event_line"
	// ConflictNoLine keeps no waitlist: sold out means sold out.
	ConflictNoLine Conflict = "no_line"
)

// VoucherUse says whether a booking takes a voucher code.
type VoucherUse string

const (
	// VoucherOff refuses codes.
	VoucherOff VoucherUse = "off"
	// VoucherOptional accepts a code.
	VoucherOptional VoucherUse = "optional"
	// VoucherRequired only lets people with a valid code book.
	VoucherRequired VoucherUse = "required"
)

// WindowUse says whether an event must have a booking window.
type WindowUse string

const (
	// WindowOptional allows events without opening and closing times.
	WindowOptional WindowUse = "optional"
	// WindowRequired demands both times.
	WindowRequired WindowUse = "required"
)

const (
	maxPerPersonLimit = 10
	maxHoldMinutes    = 60
)

// Rules are the booking rules of one event: everything the scenarios (concert,
// cinema, limited event, ...) differ in, and nothing else.
type Rules struct {
	SeatChoice SeatChoice `json:"seat_choice"` // empty for a general event
	Conflict   Conflict   `json:"conflict"`
	// MaxPerPerson is how many active bookings one email may have.
	MaxPerPerson int `json:"max_per_person"`
	// HoldMinutes is how long a picked seat stays reserved during checkout;
	// 0 means the server default.
	HoldMinutes int        `json:"hold_minutes"`
	Voucher     VoucherUse `json:"voucher"`
	Window      WindowUse  `json:"window"`
}

// validateRules checks rules against the kind of event they are for.
func validateRules(r Rules, kind Kind) (Rules, error) {
	bad := func(msg string) (Rules, error) {
		return Rules{}, fmt.Errorf("%w: rules: %s", ErrInvalidInput, msg)
	}
	if kind == KindGeneral {
		r.SeatChoice = ""
	} else if r.SeatChoice != SeatPick && r.SeatChoice != SeatAssigned {
		return bad(`seat_choice must be "pick" or "assigned"`)
	}
	switch r.Conflict {
	case ConflictEventLine, ConflictNoLine:
	case ConflictSeatLine:
		if r.SeatChoice != SeatPick {
			return bad(`conflict "seat_line" needs a seated event with seat_choice "pick"`)
		}
	default:
		return bad(`conflict must be "seat_line", "event_line" or "no_line"`)
	}
	if r.MaxPerPerson < 1 || r.MaxPerPerson > maxPerPersonLimit {
		return bad(fmt.Sprintf("max_per_person must be between 1 and %d", maxPerPersonLimit))
	}
	if r.HoldMinutes < 0 || r.HoldMinutes > maxHoldMinutes {
		return bad(fmt.Sprintf("hold_minutes must be between 0 and %d", maxHoldMinutes))
	}
	switch r.Voucher {
	case VoucherOff, VoucherOptional, VoucherRequired:
	default:
		return bad(`voucher must be "off", "optional" or "required"`)
	}
	if r.Window != WindowOptional && r.Window != WindowRequired {
		return bad(`window must be "optional" or "required"`)
	}
	return r, nil
}

// validateWindow checks the booking window of an event.
func validateWindow(r Rules, opens, closes *time.Time, startsAt time.Time) error {
	if r.Window == WindowRequired && (opens == nil || closes == nil) {
		return fmt.Errorf("%w: this template needs booking_opens_at and booking_closes_at", ErrInvalidInput)
	}
	if opens != nil && closes != nil && !opens.Before(*closes) {
		return fmt.Errorf("%w: booking_opens_at must be before booking_closes_at", ErrInvalidInput)
	}
	if opens != nil && !opens.Before(startsAt) {
		return fmt.Errorf("%w: booking_opens_at must be before the event starts", ErrInvalidInput)
	}
	if closes != nil && closes.After(startsAt) {
		return fmt.Errorf("%w: booking_closes_at cannot be after the event starts", ErrInvalidInput)
	}
	return nil
}

// checkOpen reports whether ev takes new bookings, waitlist places and holds.
func (ev Event) checkOpen(now time.Time) error {
	switch {
	case ev.StartsAt.Before(now):
		return fmt.Errorf("%w: %s", ErrPastEvent, ev.Title)
	case ev.BookingOpensAt != nil && now.Before(*ev.BookingOpensAt):
		return ErrBookingNotOpen
	case ev.BookingClosesAt != nil && !now.Before(*ev.BookingClosesAt):
		return ErrBookingClosed
	}
	return nil
}

// Template is a scenario: the starting values of a new event. Creating an event
// copies them, so a template can change later without touching running events.
type Template struct {
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Builtin     bool       `json:"builtin"`
	Kind        Kind       `json:"kind"`
	SeatsPerRow *int       `json:"seats_per_row"`
	RowLabels   *RowLabels `json:"row_labels"`
	AisleAfter  *int       `json:"aisle_after"`
	Capacity    int        `json:"capacity"`
	Rules       Rules      `json:"rules"`
	FlowSteps   []FlowStep `json:"flow_steps"`
	// Look is the look events get; empty follows the site.
	Look string `json:"look"`
}

// CustomTemplate is the key of the blank template, used when none is named.
const CustomTemplate = "custom"

func ptr[T any](v T) *T { return &v }

// BuiltinTemplates returns the scenarios that ship with the server.
func BuiltinTemplates() []Template {
	return []Template{
		{
			Key: "concert", Name: "Concert", Builtin: true,
			Description: "Numbered seats, up to 4 per person. A returned ticket goes to whoever joined the waitlist first.",
			Kind:        KindSeated, SeatsPerRow: ptr(20), RowLabels: ptr(RowLabelsLetters), AisleAfter: ptr(10),
			Capacity: 400,
			Rules: Rules{
				SeatChoice: SeatPick, Conflict: ConflictEventLine, MaxPerPerson: 4,
				HoldMinutes: 10, Voucher: VoucherOptional, Window: WindowOptional,
			},
			FlowSteps: []FlowStep{},
		},
		{
			Key: "cinema", Name: "Cinema", Builtin: true,
			Description: "One screening at one branch. Pick a seat and hold it for 5 minutes. A taken seat has its own waitlist.",
			Kind:        KindSeated, SeatsPerRow: ptr(12), RowLabels: ptr(RowLabelsLetters), AisleAfter: ptr(6),
			Capacity: 120,
			Rules: Rules{
				SeatChoice: SeatPick, Conflict: ConflictSeatLine, MaxPerPerson: 8,
				HoldMinutes: 5, Voucher: VoucherOptional, Window: WindowOptional,
			},
			FlowSteps: []FlowStep{{
				Key: "snacks", Title: "Snacks", Kind: FlowMulti,
				Options: []FlowOption{
					{ID: "popcorn", Label: "Popcorn"},
					{ID: "drink", Label: "Soft drink"},
				},
			}},
		},
		{
			Key: "limited", Name: "Limited event", Builtin: true,
			Description: "A fixed number of places and a fixed booking window. One place per person, no waitlist.",
			Kind:        KindGeneral,
			Capacity:    50,
			Rules: Rules{
				Conflict: ConflictNoLine, MaxPerPerson: 1,
				Voucher: VoucherOptional, Window: WindowRequired,
			},
			FlowSteps: []FlowStep{},
		},
		{
			Key: "theatre", Name: "Theatre", Builtin: true,
			Description: "The house gives out the best free seats from the front. Up to 6 per person, one waitlist.",
			Kind:        KindSeated, SeatsPerRow: ptr(14), RowLabels: ptr(RowLabelsLetters), AisleAfter: ptr(7),
			Capacity: 280,
			Rules: Rules{
				SeatChoice: SeatAssigned, Conflict: ConflictEventLine, MaxPerPerson: 6,
				Voucher: VoucherOptional, Window: WindowOptional,
			},
			FlowSteps: []FlowStep{},
		},
		{
			Key: "match", Name: "Match day", Builtin: true,
			Description: "Numbered rows, 3 minutes to check out, up to 4 per person. A seat you want has its own waitlist.",
			Kind:        KindSeated, SeatsPerRow: ptr(20), RowLabels: ptr(RowLabelsNumbers), AisleAfter: ptr(10),
			Capacity: 1000,
			Rules: Rules{
				SeatChoice: SeatPick, Conflict: ConflictSeatLine, MaxPerPerson: 4,
				HoldMinutes: 3, Voucher: VoucherOff, Window: WindowRequired,
			},
			FlowSteps: []FlowStep{{
				Key: "side", Title: "Who do you support", Kind: FlowChoice, Required: true,
				Options: []FlowOption{{ID: "home", Label: "Home"}, {ID: "away", Label: "Away"}},
			}},
		},
		{
			Key: "festival", Name: "Festival", Builtin: true,
			Description: "General admission with a big capacity. Up to 6 passes per person, one waitlist.",
			Kind:        KindGeneral,
			Capacity:    5000,
			Rules: Rules{
				Conflict: ConflictEventLine, MaxPerPerson: 6,
				Voucher: VoucherOptional, Window: WindowOptional,
			},
			FlowSteps: []FlowStep{{
				Key: "camping", Title: "Camping", Kind: FlowChoice,
				Options: []FlowOption{{ID: "none", Label: "No tent"}, {ID: "tent", Label: "Own tent"}, {ID: "van", Label: "Van"}},
			}},
		},
		{
			Key: "workshop", Name: "Workshop", Builtin: true,
			Description: "A small class. One place per person, a question about experience, and a waitlist.",
			Kind:        KindGeneral,
			Capacity:    16,
			Rules: Rules{
				Conflict: ConflictEventLine, MaxPerPerson: 1,
				Voucher: VoucherOptional, Window: WindowOptional,
			},
			FlowSteps: []FlowStep{
				{
					Key: "level", Title: "Experience", Kind: FlowChoice, Required: true,
					Options: []FlowOption{{ID: "first", Label: "First time"}, {ID: "some", Label: "Some"}, {ID: "regular", Label: "Regular"}},
				},
				{Key: "notes", Title: "Anything we should know", Kind: FlowText},
			},
		},
		{
			Key: "members", Name: "Members' night", Builtin: true,
			Description: "Only people with a code can book, two seats each, inside a booking window. No waitlist.",
			Kind:        KindSeated, SeatsPerRow: ptr(10), RowLabels: ptr(RowLabelsLetters), AisleAfter: ptr(5),
			Capacity: 100,
			Rules: Rules{
				SeatChoice: SeatPick, Conflict: ConflictNoLine, MaxPerPerson: 2,
				HoldMinutes: 10, Voucher: VoucherRequired, Window: WindowRequired,
			},
			FlowSteps: []FlowStep{},
		},
		{
			Key: "entry", Name: "Timed entry", Builtin: true,
			Description: "A museum or a tour: one time slot with a fixed number of people, up to 8 per booker.",
			Kind:        KindGeneral,
			Capacity:    40,
			Rules: Rules{
				Conflict: ConflictEventLine, MaxPerPerson: 8,
				Voucher: VoucherOptional, Window: WindowOptional,
			},
			FlowSteps: []FlowStep{{
				Key: "guide", Title: "Audio guide", Kind: FlowMulti,
				Options: []FlowOption{{ID: "vi", Label: "Vietnamese"}, {ID: "en", Label: "English"}},
			}},
		},
		{
			Key: CustomTemplate, Name: "Custom", Builtin: true,
			Description: "Start from the plain rules and set each one yourself.",
			Kind:        KindSeated, SeatsPerRow: ptr(DefaultSeatsPerRow), RowLabels: ptr(DefaultRowLabels), AisleAfter: ptr(DefaultAisleAfter),
			Capacity: 40,
			Rules: Rules{
				SeatChoice: SeatPick, Conflict: ConflictEventLine, MaxPerPerson: 1,
				Voucher: VoucherOff, Window: WindowOptional,
			},
			FlowSteps: []FlowStep{},
		},
	}
}

var templateKeyRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// validateTemplate normalizes a template an organizer wants to save.
func validateTemplate(t Template) (Template, error) {
	t.Name = strings.TrimSpace(t.Name)
	t.Description = strings.TrimSpace(t.Description)
	t.Builtin = false
	if !templateKeyRe.MatchString(t.Key) {
		return t, fmt.Errorf("%w: template key must be lowercase letters, digits and dashes, at most 40", ErrInvalidInput)
	}
	for _, b := range BuiltinTemplates() {
		if b.Key == t.Key {
			return t, fmt.Errorf("%w: %q is a built-in template, pick another key", ErrInvalidInput, t.Key)
		}
	}
	if t.Name == "" || len(t.Name) > 80 || len(t.Description) > 300 {
		return t, fmt.Errorf("%w: a template needs a name of 1-80 characters and a description of at most 300", ErrInvalidInput)
	}
	if t.Capacity <= 0 {
		return t, fmt.Errorf("%w: capacity must be greater than zero", ErrInvalidInput)
	}
	seating, err := resolveLayout(t.Kind, t.SeatsPerRow, t.RowLabels, t.AisleAfter)
	if err != nil {
		return t, err
	}
	t.Kind, t.SeatsPerRow, t.RowLabels, t.AisleAfter = seating.kind, seating.seatsPerRow, seating.rowLabels, seating.aisleAfter
	if t.Rules, err = validateRules(t.Rules, t.Kind); err != nil {
		return t, err
	}
	t.FlowSteps, err = ValidateFlowSteps(t.FlowSteps)
	return t, err
}
