package registration

import (
	"fmt"
	"regexp"
	"strconv"
)

var (
	letterSeatRe = regexp.MustCompile(`^([A-Z]{1,3})([1-9][0-9]?)$`)
	numberSeatRe = regexp.MustCompile(`^([1-9][0-9]{0,6})-([1-9][0-9]?)$`)
)

// seatLabel names the n-th seat (1-based) of a seated event, row by row. It
// must stay in step with seatLabel in web/src/features/events/layout.ts.
func seatLabel(n int, ev Event) string {
	perRow := *ev.SeatsPerRow
	row, place := (n-1)/perRow, (n-1)%perRow+1
	if *ev.RowLabels == RowLabelsNumbers {
		return fmt.Sprintf("%d-%d", row+1, place)
	}
	// A..Z, then AA, AB, ... like spreadsheet columns.
	name := ""
	for r := row + 1; r > 0; r = (r - 1) / 26 {
		name = string(rune('A'+(r-1)%26)) + name
	}
	return name + strconv.Itoa(place)
}

// seatIndex is the reverse of seatLabel. A label that does not name a seat
// within the event's capacity is ErrInvalidInput.
func seatIndex(seat string, ev Event) (int, error) {
	unknown := fmt.Errorf("%w: %q is not a seat of this event", ErrInvalidInput, seat)
	if ev.Kind != KindSeated || ev.SeatsPerRow == nil || ev.RowLabels == nil {
		return 0, unknown
	}
	row, place := 0, 0
	if *ev.RowLabels == RowLabelsNumbers {
		m := numberSeatRe.FindStringSubmatch(seat)
		if m == nil {
			return 0, unknown
		}
		row, _ = strconv.Atoi(m[1])
		place, _ = strconv.Atoi(m[2])
	} else {
		m := letterSeatRe.FindStringSubmatch(seat)
		if m == nil {
			return 0, unknown
		}
		for _, c := range m[1] {
			row = row*26 + int(c-'A') + 1
		}
		place, _ = strconv.Atoi(m[2])
	}
	n := (row-1)**ev.SeatsPerRow + place
	if place > *ev.SeatsPerRow || n > ev.Capacity {
		return 0, unknown
	}
	return n, nil
}
