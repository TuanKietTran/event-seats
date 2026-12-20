package registration

import (
	"fmt"
	"time"
)

// CreateOptions carries the optional fields of a new event. A zero Kind means
// KindSeated.
type CreateOptions struct {
	Kind        Kind
	SeatsPerRow *int
	RowLabels   *RowLabels
	AisleAfter  *int

	// FlowSteps are the optional booking-flow panels; nil means none.
	FlowSteps []FlowStep
}

// EventPatch is the partial update of an event. A nil field means "not sent".
// Kind is deliberately absent: the type of an event cannot change after it is
// created.
type EventPatch struct {
	Title       *string
	StartsAt    *time.Time
	Capacity    *int
	SeatsPerRow *int
	RowLabels   *RowLabels
	AisleAfter  *int

	// FlowSteps replaces the whole flow when sent (nil = not sent).
	FlowSteps *[]FlowStep
}

// Empty reports whether the patch carries no field at all.
func (p EventPatch) Empty() bool {
	return p.Title == nil && p.StartsAt == nil && p.Capacity == nil &&
		p.SeatsPerRow == nil && p.RowLabels == nil && p.AisleAfter == nil &&
		p.FlowSteps == nil
}

// layout is the resolved seat layout of one event. Its fields are nil for a
// general event.
type layout struct {
	kind        Kind
	seatsPerRow *int
	rowLabels   *RowLabels
	aisleAfter  *int
}

// resolveLayout validates the kind and layout fields and fills in the seated
// defaults.
func resolveLayout(kind Kind, seatsPerRow *int, rowLabels *RowLabels, aisleAfter *int) (layout, error) {
	switch kind {
	case "", KindSeated:
	case KindGeneral:
		if seatsPerRow != nil || rowLabels != nil || aisleAfter != nil {
			return layout{}, fmt.Errorf("%w: layout fields are not allowed on a general event", ErrInvalidInput)
		}
		return layout{kind: KindGeneral}, nil
	default:
		return layout{}, fmt.Errorf("%w: kind must be %q or %q", ErrInvalidInput, KindSeated, KindGeneral)
	}

	seated := layout{kind: KindSeated}

	seats, err := checkInt(seatsPerRow, DefaultSeatsPerRow, 1, maxSeatsPerRow)
	if err != nil {
		return layout{}, err
	}
	seated.seatsPerRow = &seats

	switch {
	case rowLabels == nil:
		label := DefaultRowLabels
		seated.rowLabels = &label
	case *rowLabels == RowLabelsLetters || *rowLabels == RowLabelsNumbers:
		seated.rowLabels = rowLabels
	default:
		return layout{}, fmt.Errorf("%w: row_labels must be %q or %q", ErrInvalidInput, RowLabelsLetters, RowLabelsNumbers)
	}

	// The aisle sits after a seat in the same row, and 0 means no aisle.
	aisle, err := checkInt(aisleAfter, DefaultAisleAfter, 0, seats-1)
	if err != nil {
		return layout{}, err
	}
	seated.aisleAfter = &aisle

	return seated, nil
}

// checkInt returns the value when one is given, def otherwise, and checks the
// range.
func checkInt(value *int, def, min, max int) (int, error) {
	n := def
	if value != nil {
		n = *value
	}
	if n < min || n > max {
		return 0, fmt.Errorf("%w: value must be between %d and %d", ErrInvalidInput, min, max)
	}
	return n, nil
}
