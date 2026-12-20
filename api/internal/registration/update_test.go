package registration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// createEvent builds an event through the store and removes it after the test.
func createEvent(t *testing.T, store *registration.Store, pool *pgxpool.Pool, title string, startsAt time.Time, capacity int, opts registration.CreateOptions) registration.EventSummary {
	t.Helper()
	ev, err := store.CreateEvent(context.Background(), title, startsAt, capacity, opts)
	if err != nil {
		t.Fatalf("create %q: %v", title, err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM registrations WHERE event_id = $1`, ev.ID)
		_, _ = pool.Exec(ctx, `DELETE FROM events WHERE id = $1`, ev.ID)
	})
	return ev
}

func strPtr(s string) *string { return &s }
func intPtr(n int) *int       { return &n }

func TestCreateEventKindAndLayout(t *testing.T) {
	store, pool := openTestStore(t)
	ctx := context.Background()
	future := time.Now().UTC().Add(24 * time.Hour)

	// A seated event with an explicit layout reads the layout back.
	seated := createEvent(t, store, pool, "Seated Layout Test", future, 6, registration.CreateOptions{
		SeatsPerRow: intPtr(3),
		RowLabels:   labelPtr(registration.RowLabelsNumbers),
		AisleAfter:  intPtr(1),
	})
	if seated.Kind != registration.KindSeated {
		t.Errorf("seated kind = %q, want seated", seated.Kind)
	}
	if seated.SeatsPerRow == nil || *seated.SeatsPerRow != 3 {
		t.Errorf("seats_per_row = %v, want 3", seated.SeatsPerRow)
	}
	if seated.RowLabels == nil || *seated.RowLabels != registration.RowLabelsNumbers {
		t.Errorf("row_labels = %v, want numbers", seated.RowLabels)
	}
	if seated.AisleAfter == nil || *seated.AisleAfter != 1 {
		t.Errorf("aisle_after = %v, want 1", seated.AisleAfter)
	}

	// A seated event with no layout fields gets the defaults.
	defaulted := createEvent(t, store, pool, "Seated Default Test", future, 4, registration.CreateOptions{})
	if defaulted.Kind != registration.KindSeated {
		t.Errorf("default kind = %q, want seated", defaulted.Kind)
	}
	if defaulted.SeatsPerRow == nil || *defaulted.SeatsPerRow != 8 {
		t.Errorf("default seats_per_row = %v, want 8", defaulted.SeatsPerRow)
	}
	if defaulted.RowLabels == nil || *defaulted.RowLabels != registration.RowLabelsLetters {
		t.Errorf("default row_labels = %v, want letters", defaulted.RowLabels)
	}
	if defaulted.AisleAfter == nil || *defaulted.AisleAfter != 0 {
		t.Errorf("default aisle_after = %v, want 0", defaulted.AisleAfter)
	}

	// A general event carries no layout at all.
	general := createEvent(t, store, pool, "General Layout Test", future, 30, registration.CreateOptions{
		Kind: registration.KindGeneral,
	})
	if general.Kind != registration.KindGeneral {
		t.Errorf("general kind = %q, want general", general.Kind)
	}
	if general.SeatsPerRow != nil || general.RowLabels != nil || general.AisleAfter != nil {
		t.Errorf("general layout = (%v, %v, %v), want all nil", general.SeatsPerRow, general.RowLabels, general.AisleAfter)
	}

	// The detail read returns the same layout.
	detail, _, err := store.EventDetail(ctx, general.ID)
	if err != nil {
		t.Fatalf("event detail: %v", err)
	}
	if detail.Kind != registration.KindGeneral || detail.SeatsPerRow != nil {
		t.Errorf("detail of general event = (%q, %v), want (general, nil)", detail.Kind, detail.SeatsPerRow)
	}
	detailSeated, _, err := store.EventDetail(ctx, seated.ID)
	if err != nil {
		t.Fatalf("event detail: %v", err)
	}
	if detailSeated.SeatsPerRow == nil || *detailSeated.SeatsPerRow != 3 {
		t.Errorf("detail seats_per_row = %v, want 3", detailSeated.SeatsPerRow)
	}

	// Layout fields on a general event are rejected.
	if _, err := store.CreateEvent(ctx, "General With Layout", future, 10, registration.CreateOptions{
		Kind:        registration.KindGeneral,
		SeatsPerRow: intPtr(4),
	}); !errors.Is(err, registration.ErrInvalidInput) {
		t.Errorf("general event with seats_per_row err = %v, want ErrInvalidInput", err)
	}
	if _, err := store.CreateEvent(ctx, "General With Aisle", future, 10, registration.CreateOptions{
		Kind:       registration.KindGeneral,
		AisleAfter: intPtr(0),
	}); !errors.Is(err, registration.ErrInvalidInput) {
		t.Errorf("general event with aisle_after err = %v, want ErrInvalidInput", err)
	}

	// Out of range and unknown values are rejected too.
	if _, err := store.CreateEvent(ctx, "Too Many Per Row", future, 10, registration.CreateOptions{
		SeatsPerRow: intPtr(21),
	}); !errors.Is(err, registration.ErrInvalidInput) {
		t.Errorf("seats_per_row 21 err = %v, want ErrInvalidInput", err)
	}
	if _, err := store.CreateEvent(ctx, "Aisle Too Far", future, 10, registration.CreateOptions{
		SeatsPerRow: intPtr(3),
		AisleAfter:  intPtr(3),
	}); !errors.Is(err, registration.ErrInvalidInput) {
		t.Errorf("aisle_after 3 of 3 err = %v, want ErrInvalidInput", err)
	}
	if _, err := store.CreateEvent(ctx, "Bad Row Labels", future, 10, registration.CreateOptions{
		RowLabels: labelPtr(registration.RowLabels("roman")),
	}); !errors.Is(err, registration.ErrInvalidInput) {
		t.Errorf("row_labels roman err = %v, want ErrInvalidInput", err)
	}
	if _, err := store.CreateEvent(ctx, "Bad Kind", future, 10, registration.CreateOptions{
		Kind: registration.Kind("standing"),
	}); !errors.Is(err, registration.ErrInvalidInput) {
		t.Errorf("kind standing err = %v, want ErrInvalidInput", err)
	}
}

func TestUpdateEventPromotesWaitlistOnCapacityRaise(t *testing.T) {
	store, pool := openTestStore(t)
	ctx := context.Background()
	eventID := createTestEvent(t, store, pool, "Update Promote Test", time.Now().UTC().Add(24*time.Hour), 2)

	var (
		promoted []int64
	)
	store.SetEnqueueFunc(func(_ context.Context, _ pgx.Tx, args registration.JobArgs) error {
		if args.Kind() == "registration.promoted" {
			if pa, ok := args.(registration.PromotedJobArgs); ok {
				promoted = append(promoted, pa.RegistrationID)
			}
		}
		return nil
	})

	// Two confirmed, three waitlisted.
	ids := make([]int64, 0, 5)
	for _, name := range []string{"Ada", "Bo", "Cy", "Di", "El"} {
		reg, err := store.Signup(ctx, eventID, name, lower(name)+"@example.com")
		if err != nil {
			t.Fatalf("signup %s: %v", name, err)
		}
		ids = append(ids, reg.ID)
	}

	// Capacity 2 -> 4 promotes the first two in line, in order, once each.
	first, err := store.UpdateEvent(ctx, eventID, registration.EventPatch{Capacity: intPtr(4)})
	if err != nil {
		t.Fatalf("update capacity: %v", err)
	}
	if first.Capacity != 4 {
		t.Errorf("capacity = %d, want 4", first.Capacity)
	}
	if first.ConfirmedCount != 4 {
		t.Errorf("confirmed = %d, want 4", first.ConfirmedCount)
	}
	if first.WaitlistedCount != 1 {
		t.Errorf("waitlisted = %d, want 1", first.WaitlistedCount)
	}
	if len(promoted) != 2 || promoted[0] != ids[2] || promoted[1] != ids[3] {
		t.Errorf("promoted = %v, want [%d %d]", promoted, ids[2], ids[3])
	}

	// Sending the same capacity again promotes nobody.
	second, err := store.UpdateEvent(ctx, eventID, registration.EventPatch{Capacity: intPtr(4)})
	if err != nil {
		t.Fatalf("repeat update: %v", err)
	}
	if second.ConfirmedCount != 4 || len(promoted) != 2 {
		t.Errorf("after repeat: confirmed = %d, promoted jobs = %d, want 4 and 2", second.ConfirmedCount, len(promoted))
	}
}

func TestUpdateEventRejectsBadEdits(t *testing.T) {
	store, pool := openTestStore(t)
	ctx := context.Background()
	future := time.Now().UTC().Add(24 * time.Hour)

	// Capacity below the confirmed count.
	eventID := createTestEvent(t, store, pool, "Update Below Confirmed", future, 3)
	for _, name := range []string{"Fay", "Gil", "Hank"} {
		if _, err := store.Signup(ctx, eventID, name, lower(name)+"@example.com"); err != nil {
			t.Fatalf("signup %s: %v", name, err)
		}
	}
	if _, err := store.UpdateEvent(ctx, eventID, registration.EventPatch{Capacity: intPtr(2)}); !errors.Is(err, registration.ErrCapacityBelowConfirmed) {
		t.Errorf("lowering capacity err = %v, want ErrCapacityBelowConfirmed", err)
	}
	// The event is untouched by the rejected update.
	ev, err := store.FetchEvent(ctx, eventID)
	if err != nil {
		t.Fatalf("fetch event: %v", err)
	}
	if ev.Capacity != 3 {
		t.Errorf("capacity = %d, want 3", ev.Capacity)
	}

	// A past event cannot be edited.
	pastID := createTestEvent(t, store, pool, "Update Past Event", time.Now().UTC().Add(-24*time.Hour), 2)
	if _, err := store.UpdateEvent(ctx, pastID, registration.EventPatch{Title: strPtr("New title")}); !errors.Is(err, registration.ErrPastEvent) {
		t.Errorf("past event err = %v, want ErrPastEvent", err)
	}

	// An unknown event is not found.
	if _, err := store.UpdateEvent(ctx, 999999999, registration.EventPatch{Capacity: intPtr(5)}); !errors.Is(err, registration.ErrEventNotFound) {
		t.Errorf("unknown event err = %v, want ErrEventNotFound", err)
	}

	// An empty patch is rejected.
	if _, err := store.UpdateEvent(ctx, eventID, registration.EventPatch{}); !errors.Is(err, registration.ErrInvalidInput) {
		t.Errorf("empty patch err = %v, want ErrInvalidInput", err)
	}

	// Layout fields on a general event are rejected.
	generalID := createEvent(t, store, pool, "Update General Layout", future, 20, registration.CreateOptions{
		Kind: registration.KindGeneral,
	}).ID
	if _, err := store.UpdateEvent(ctx, generalID, registration.EventPatch{SeatsPerRow: intPtr(5)}); !errors.Is(err, registration.ErrInvalidInput) {
		t.Errorf("layout on general err = %v, want ErrInvalidInput", err)
	}

	// Title and date edits work, and the untouched fields survive.
	newStartsAt := truncateToMicros(future.Add(48 * time.Hour))
	edited, err := store.UpdateEvent(ctx, eventID, registration.EventPatch{
		Title:    strPtr("Renamed update test"),
		StartsAt: ptrTime(future.Add(48 * time.Hour)),
	})
	if err != nil {
		t.Fatalf("title/date update: %v", err)
	}
	if edited.Title != "Renamed update test" {
		t.Errorf("title = %q, want the new title", edited.Title)
	}
	if !edited.StartsAt.Equal(newStartsAt) {
		t.Errorf("starts_at = %v, want the new date %v", edited.StartsAt, newStartsAt)
	}
	if edited.Capacity != 3 {
		t.Errorf("capacity = %d, want the old 3", edited.Capacity)
	}
}

// truncateToMicros rounds a time down to what Postgres keeps in a timestamptz.
func truncateToMicros(t time.Time) time.Time {
	return time.Unix(t.Unix(), int64(t.Nanosecond()/1000)*1000).UTC()
}

func ptrTime(t time.Time) *time.Time { return &t }

func labelPtr(l registration.RowLabels) *registration.RowLabels { return &l }

func lower(s string) string {
	out := []byte(s)
	for i, c := range out {
		if c >= 'A' && c <= 'Z' {
			out[i] = c + 32
		}
	}
	return string(out)
}
