package registration

import "testing"

func TestSeatLabelsRoundTrip(t *testing.T) {
	perRow, letters, numbers := 7, RowLabelsLetters, RowLabelsNumbers
	for _, labels := range []*RowLabels{&letters, &numbers} {
		ev := Event{Kind: KindSeated, Capacity: 7 * 800, SeatsPerRow: &perRow, RowLabels: labels}
		seen := map[string]bool{}
		for n := 1; n <= ev.Capacity; n++ {
			seat := seatLabel(n, ev)
			if got, err := seatIndex(seat, ev); err != nil || got != n || seen[seat] {
				t.Fatalf("seat %d is %q, which reads back as %d (%v)", n, seat, got, err)
			}
			seen[seat] = true
		}
	}
	ev := Event{Kind: KindSeated, Capacity: 10, SeatsPerRow: &perRow, RowLabels: &letters}
	for _, seat := range []string{"", "A0", "A8", "B4", "a1", "A01", "1-1", "A1 "} {
		if n, err := seatIndex(seat, ev); err == nil {
			t.Errorf("seat %q reads as %d, want an error", seat, n)
		}
	}
	if got := seatLabel(26*7+1, Event{SeatsPerRow: &perRow, RowLabels: &letters}); got != "AA1" {
		t.Errorf("row 27 starts with %q, want AA1", got)
	}
}
