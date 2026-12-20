package queue_test

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TuanKietTran/event-seats/api/internal/db/migrations"
	"github.com/TuanKietTran/event-seats/api/internal/queue"
	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

func TestFIFOPromotionViaQueue(t *testing.T) {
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

	store := registration.NewStore(pool)
	q, err := queue.NewQueue(ctx, pool, store, nil, slog.Default())
	if err != nil {
		t.Fatalf("new queue: %v", err)
	}
	store.SetEnqueueFunc(q.InsertTx)

	if err := q.Start(ctx); err != nil {
		t.Fatalf("start queue: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = q.Stop(stopCtx)
	})

	ev, err := store.CreateEvent(ctx, "FIFO Queue Test", time.Now().UTC().Add(24*time.Hour), 1, registration.CreateOptions{})
	if err != nil {
		t.Fatalf("create event: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM registrations WHERE event_id = $1`, ev.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM events WHERE id = $1`, ev.ID)
	})

	first, err := store.Signup(ctx, ev.ID, "Alice", "alice@example.com")
	if err != nil || first.Status != registration.Confirmed {
		t.Fatalf("signup alice = (%+v, %v), want confirmed", first, err)
	}
	wait1, err := store.Signup(ctx, ev.ID, "Bob", "bob@example.com")
	if err != nil || wait1.Status != registration.Waitlisted {
		t.Fatalf("signup bob = (%+v, %v), want waitlisted", wait1, err)
	}
	wait2, err := store.Signup(ctx, ev.ID, "Carol", "carol@example.com")
	if err != nil || wait2.Status != registration.Waitlisted {
		t.Fatalf("signup carol = (%+v, %v), want waitlisted", wait2, err)
	}

	// Cancel Alice; River seat.released worker should promote Bob (FIFO) and keep Carol waitlisted #1.
	if _, changed, err := store.Cancel(ctx, first.ID); err != nil || !changed {
		t.Fatalf("cancel alice = (%v, %v), want changed=true", changed, err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		bob, err := store.Registration(ctx, wait1.ID)
		if err != nil {
			t.Fatalf("fetch bob: %v", err)
		}
		if bob.Status == registration.Confirmed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for Bob to be promoted; status = %s", bob.Status)
		}
		time.Sleep(50 * time.Millisecond)
	}

	carol, err := store.Registration(ctx, wait2.ID)
	if err != nil {
		t.Fatalf("fetch carol: %v", err)
	}
	if carol.Status != registration.Waitlisted || carol.WaitlistPosition == nil || *carol.WaitlistPosition != 1 {
		t.Fatalf("carol = %+v, want waitlisted #1", carol)
	}

	// Compensation: if the event is now in the past, PromoteNext leaves a freed seat open.
	store.SetNowFunc(func() time.Time { return ev.StartsAt.Add(time.Hour) })
	if _, _, err := store.Cancel(ctx, wait1.ID); err != nil {
		t.Fatalf("cancel bob: %v", err)
	}
	promoted, err := store.PromoteNext(ctx, ev.ID)
	if err != nil {
		t.Fatalf("promote past event: %v", err)
	}
	if promoted {
		t.Fatalf("expected PromoteNext on past event to leave seat open")
	}
}
