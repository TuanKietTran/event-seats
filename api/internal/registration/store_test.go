package registration_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TuanKietTran/event-seats/api/internal/db/migrations"
	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

func openTestStore(t *testing.T) (*registration.Store, *pgxpool.Pool) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}

	ctx := context.Background()
	if err := migrations.Apply(ctx, url); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connect pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return registration.NewStore(pool), pool
}

func createTestEvent(t *testing.T, store *registration.Store, pool *pgxpool.Pool, title string, startsAt time.Time, capacity int) int64 {
	t.Helper()
	ev, err := store.CreateEvent(context.Background(), title, startsAt, capacity, registration.CreateOptions{})
	if err != nil {
		t.Fatalf("create event: %v", err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM registrations WHERE event_id = $1`, ev.ID)
		_, _ = pool.Exec(ctx, `DELETE FROM events WHERE id = $1`, ev.ID)
	})
	return ev.ID
}

func TestSignupCapacityAndValidation(t *testing.T) {
	store, pool := openTestStore(t)
	ctx := context.Background()

	var enqueued []registration.JobArgs
	store.SetEnqueueFunc(func(_ context.Context, _ pgx.Tx, args registration.JobArgs) error {
		enqueued = append(enqueued, args)
		return nil
	})

	futureID := createTestEvent(t, store, pool, "Capacity Test", time.Now().UTC().Add(24*time.Hour), 2)
	pastID := createTestEvent(t, store, pool, "Past Test", time.Now().UTC().Add(-24*time.Hour), 2)

	// Unknown event -> ErrEventNotFound.
	if _, err := store.Signup(ctx, 999999999, "Ghost", "ghost@example.com"); !errors.Is(err, registration.ErrEventNotFound) {
		t.Fatalf("unknown event err = %v, want ErrEventNotFound", err)
	}

	// Past event -> ErrPastEvent and recorded as rejected.
	pastReg, err := store.Signup(ctx, pastID, "Late", "late@example.com")
	if !errors.Is(err, registration.ErrPastEvent) {
		t.Fatalf("past event err = %v, want ErrPastEvent", err)
	}
	if pastReg == nil || pastReg.Status != registration.Rejected {
		t.Fatalf("past registration = %+v, want status rejected", pastReg)
	}

	// First two signups fill capacity.
	r1, err := store.Signup(ctx, futureID, "Alice", "alice@example.com")
	if err != nil {
		t.Fatalf("signup r1: %v", err)
	}
	if r1.Status != registration.Confirmed {
		t.Fatalf("r1 status = %s, want confirmed", r1.Status)
	}

	// Duplicate active email (case-insensitive) -> ErrDuplicateEmail.
	if _, err := store.Signup(ctx, futureID, "Alice Dup", "ALICE@example.com"); !errors.Is(err, registration.ErrDuplicateEmail) {
		t.Fatalf("duplicate email err = %v, want ErrDuplicateEmail", err)
	}

	r2, err := store.Signup(ctx, futureID, "Bob", "bob@example.com")
	if err != nil {
		t.Fatalf("signup r2: %v", err)
	}
	if r2.Status != registration.Confirmed {
		t.Fatalf("r2 status = %s, want confirmed", r2.Status)
	}

	// Third and fourth go to waitlist with FIFO positions #1 and #2.
	r3, err := store.Signup(ctx, futureID, "Carol", "carol@example.com")
	if err != nil {
		t.Fatalf("signup r3: %v", err)
	}
	if r3.Status != registration.Waitlisted || r3.WaitlistPosition == nil || *r3.WaitlistPosition != 1 {
		t.Fatalf("r3 = %+v, want waitlisted #1", r3)
	}

	r4, err := store.Signup(ctx, futureID, "Dave", "dave@example.com")
	if err != nil {
		t.Fatalf("signup r4: %v", err)
	}
	if r4.Status != registration.Waitlisted || r4.WaitlistPosition == nil || *r4.WaitlistPosition != 2 {
		t.Fatalf("r4 = %+v, want waitlisted #2", r4)
	}

	// Exactly 4 registration.notify jobs enqueued (not for rejected signups).
	if len(enqueued) != 4 {
		t.Fatalf("enqueued count = %d, want 4", len(enqueued))
	}
	for i, job := range enqueued {
		if job.Kind() != "registration.notify" {
			t.Errorf("enqueued[%d].Kind() = %q, want registration.notify", i, job.Kind())
		}
	}
}

func TestConcurrentSignupsRespectCapacity(t *testing.T) {
	store, pool := openTestStore(t)
	ctx := context.Background()

	const (
		capacity = 5
		total    = 20
	)
	eventID := createTestEvent(t, store, pool, "Concurrency Test", time.Now().UTC().Add(24*time.Hour), capacity)

	var (
		wg         sync.WaitGroup
		mu         sync.Mutex
		confirmed  int
		waitlisted int
		errs       []error
	)

	start := make(chan struct{})
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			reg, err := store.Signup(ctx, eventID, fmt.Sprintf("User %d", idx), fmt.Sprintf("user%d@example.com", idx))
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, err)
				return
			}
			switch reg.Status {
			case registration.Confirmed:
				confirmed++
			case registration.Waitlisted:
				waitlisted++
			default:
				errs = append(errs, fmt.Errorf("unexpected status %s", reg.Status))
			}
		}(i)
	}

	close(start)
	wg.Wait()

	if len(errs) > 0 {
		t.Fatalf("unexpected signup errors: %v", errs)
	}
	if confirmed != capacity {
		t.Fatalf("confirmed = %d, want %d", confirmed, capacity)
	}
	if waitlisted != total-capacity {
		t.Fatalf("waitlisted = %d, want %d", waitlisted, total-capacity)
	}

	summary, _, err := store.EventDetail(ctx, eventID)
	if err != nil {
		t.Fatalf("event detail: %v", err)
	}
	if summary.ConfirmedCount != capacity {
		t.Fatalf("db confirmed_count = %d, want %d", summary.ConfirmedCount, capacity)
	}
}

func TestCancelIdempotency(t *testing.T) {
	store, pool := openTestStore(t)
	ctx := context.Background()

	var (
		mu       sync.Mutex
		released int
	)
	store.SetEnqueueFunc(func(_ context.Context, _ pgx.Tx, args registration.JobArgs) error {
		if args.Kind() == "seat.released" {
			mu.Lock()
			released++
			mu.Unlock()
		}
		return nil
	})

	eventID := createTestEvent(t, store, pool, "Cancel Idempotency Test", time.Now().UTC().Add(24*time.Hour), 1)
	reg, err := store.Signup(ctx, eventID, "Alice", "alice@example.com")
	if err != nil {
		t.Fatalf("signup: %v", err)
	}

	first, changed1, err := store.Cancel(ctx, reg.ID)
	if err != nil {
		t.Fatalf("first cancel: %v", err)
	}
	if !changed1 || first.Status != registration.Cancelled || first.CancelledAt == nil {
		t.Fatalf("first cancel = (%+v, %v), want cancelled and changed=true", first, changed1)
	}

	second, changed2, err := store.Cancel(ctx, reg.ID)
	if err != nil {
		t.Fatalf("second cancel: %v", err)
	}
	if changed2 || second.Status != registration.Cancelled {
		t.Fatalf("second cancel = (%+v, %v), want cancelled and changed=false", second, changed2)
	}

	if released != 1 {
		t.Fatalf("seat.released jobs enqueued = %d, want 1", released)
	}

	// Cancelled email can sign up again.
	rejoined, err := store.Signup(ctx, eventID, "Alice", "alice@example.com")
	if err != nil {
		t.Fatalf("re-signup after cancel: %v", err)
	}
	if rejoined.Status != registration.Confirmed {
		t.Fatalf("rejoined status = %s, want confirmed", rejoined.Status)
	}
}

func TestNewSignupDoesNotJumpWaitlist(t *testing.T) {
	store, pool := openTestStore(t)
	ctx := context.Background()
	eventID := createTestEvent(t, store, pool, "FIFO Test", time.Now().UTC().Add(24*time.Hour), 2)

	// Two confirmed, three waitlisted.
	ids := make([]int64, 0, 5)
	for _, name := range []string{"Ann", "Ben", "Cid", "Dee", "Eve"} {
		reg, err := store.Signup(ctx, eventID, name, strings.ToLower(name)+"@example.com")
		if err != nil {
			t.Fatalf("signup %s: %v", name, err)
		}
		ids = append(ids, reg.ID)
	}

	// Cancel a confirmed person. The store has no enqueue func in tests, so
	// the seat.released promotion job never runs yet.
	if _, changed, err := store.Cancel(ctx, ids[0]); err != nil || !changed {
		t.Fatalf("cancel Ann: changed=%v err=%v", changed, err)
	}

	// A new signup must not take the freed seat while the waitlist is not
	// empty: it joins the END of the waitlist at position 4.
	late, err := store.Signup(ctx, eventID, "Fay", "fay@example.com")
	if err != nil {
		t.Fatalf("late signup: %v", err)
	}
	if late.Status != registration.Waitlisted {
		t.Fatalf("late signup status = %s, want waitlisted", late.Status)
	}
	if late.WaitlistPosition == nil || *late.WaitlistPosition != 4 {
		t.Fatalf("late signup position = %v, want 4", late.WaitlistPosition)
	}

	// Running the promotion now confirms the head of the waitlist, Cid.
	awarded, err := store.PromoteNext(ctx, eventID)
	if err != nil {
		t.Fatalf("promote: %v", err)
	}
	if !awarded {
		t.Fatal("promote: awarded=false, want true")
	}
	cid, err := store.Registration(ctx, ids[2])
	if err != nil {
		t.Fatalf("fetch cid: %v", err)
	}
	if cid.Status != registration.Confirmed {
		t.Fatalf("cid status = %s, want confirmed", cid.Status)
	}

	// The next cancel promotes the next person in line, Dee, in order.
	if _, changed, err := store.Cancel(ctx, ids[1]); err != nil || !changed {
		t.Fatalf("cancel Ben: changed=%v err=%v", changed, err)
	}
	if awarded, err := store.PromoteNext(ctx, eventID); err != nil || !awarded {
		t.Fatalf("promote second: awarded=%v err=%v", awarded, err)
	}
	dee, err := store.Registration(ctx, ids[3])
	if err != nil {
		t.Fatalf("fetch dee: %v", err)
	}
	if dee.Status != registration.Confirmed {
		t.Fatalf("dee status = %s, want confirmed", dee.Status)
	}

	// Remaining waitlist is Eve then Fay, positions 1 and 2 with no gaps.
	eve, err := store.Registration(ctx, ids[4])
	if err != nil {
		t.Fatalf("fetch eve: %v", err)
	}
	if eve.Status != registration.Waitlisted || eve.WaitlistPosition == nil || *eve.WaitlistPosition != 1 {
		t.Fatalf("eve = (+%v, %v), want waitlisted #1", eve, eve.WaitlistPosition)
	}
	lateAfter, err := store.Registration(ctx, late.ID)
	if err != nil {
		t.Fatalf("fetch late: %v", err)
	}
	if lateAfter.Status != registration.Waitlisted || lateAfter.WaitlistPosition == nil || *lateAfter.WaitlistPosition != 2 {
		t.Fatalf("fay = (+%v, %v), want waitlisted #2", lateAfter, lateAfter.WaitlistPosition)
	}
}
