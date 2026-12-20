package registration

import "testing"

func TestStateTransitions(t *testing.T) {
	all := []Status{Requested, Confirmed, Waitlisted, Rejected, Cancelled, Promoted}
	allowed := map[[2]Status]bool{
		{Requested, Confirmed}:  true,
		{Requested, Waitlisted}: true,
		{Requested, Rejected}:   true,
		{Confirmed, Cancelled}:  true,
		{Waitlisted, Cancelled}: true,
		{Waitlisted, Promoted}:  true,
		{Promoted, Confirmed}:   true,
	}

	for _, from := range all {
		for _, to := range all {
			got := CanTransition(from, to)
			want := allowed[[2]Status{from, to}]
			if got != want {
				t.Errorf("CanTransition(%q, %q) = %v, want %v", from, to, got, want)
			}
		}
	}
}
