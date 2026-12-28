// Package seed loads a small set of demo events so a fresh install has
// something to look at. It goes through the same store code as the API, so the
// confirmed and waitlisted states are the real ones, not hand-written rows.
package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// lockID serializes concurrent seed runs. The migration locks use the ids just
// below it.
const lockID int64 = 874321903

// Person is one attendee to sign up, in order.
type Person struct {
	Name  string
	Email string
}

// Seating is the seat layout of a seated event. Nil on an Event means the
// default layout.
type Seating struct {
	PerRow     int
	Labels     registration.RowLabels
	AisleAfter int // 0 = no aisle
}

// Event is one demo event. Events are matched by title, which is what makes a
// second run a no-op. StartsInDays and the clock time place it relative to the
// moment the seed runs; a negative StartsInDays places the event in the past.
type Event struct {
	Title        string
	StartsInDays int
	Hour, Minute int
	Capacity     int
	General      bool
	Seating      *Seating
	People       []Person

	// Template picks a booking scenario; empty keeps the plain rules. The
	// fields below go with it.
	Template   string
	Series     string
	Venue      string
	PriceMinor int64
	// ClosesHoursBefore opens booking now and closes it that many hours
	// before the start. 0 means no booking window.
	ClosesHoursBefore int
	// Voucher is the code every fourth person books with.
	Voucher string
	// Snacks makes every third person order from the cinema's snack step.
	Snacks bool
	// WaitFor lists seats people wait for, one entry per person. They come
	// from the end of the pool of names, after everybody in People.
	WaitFor []string
}

// booking is what person i of the event asks for.
func (e Event) booking(i int, p Person) registration.BookingRequest {
	req := registration.BookingRequest{Name: p.Name, Email: p.Email}
	if e.Voucher != "" && i%4 == 0 {
		req.Voucher = e.Voucher
	}
	if e.Snacks && i%3 == 0 {
		req.Answers = registration.Answers{"snacks": {[]string{"popcorn", "drink"}[i%2]}}
	}
	return req
}

// StartsAt returns the event's start time relative to now.
func (e Event) StartsAt(now time.Time) time.Time {
	day := now.UTC().AddDate(0, 0, e.StartsInDays)
	return time.Date(day.Year(), day.Month(), day.Day(), e.Hour, e.Minute, 0, 0, time.UTC)
}

// Result lists what a run did, by event title.
type Result struct {
	Created []string
	Skipped []string
}

// Demo returns the default data set: three base events, then the showcase
// events.
func Demo() []Event {
	base := []Event{
		{
			Title:        "Pottery workshop",
			StartsInDays: 3,
			Hour:         18,
			Minute:       30,
			Capacity:     4,
			People: []Person{
				{"Amara Osei", "amara@example.com"},
				{"Ben Carter", "ben@example.com"},
				{"Chloe Nguyen", "chloe@example.com"},
				{"Dev Patel", "dev@example.com"},
				// The next two find the event full and join the waitlist, in
				// this order. Cancelling any confirmed seat promotes Elena.
				{"Elena Rossi", "elena@example.com"},
				{"Farid Haddad", "farid@example.com"},
			},
		},
		{
			Title:        "Intro to rock climbing",
			StartsInDays: 7,
			Hour:         10,
			Minute:       0,
			Capacity:     12,
			People: []Person{
				{"Grace Kim", "grace@example.com"},
				{"Hugo Martin", "hugo@example.com"},
				{"Ines Alves", "ines@example.com"},
				{"Jonas Weber", "jonas@example.com"},
				{"Keiko Tanaka", "keiko@example.com"},
				{"Luca Ferrari", "luca@example.com"},
				{"Maya Okafor", "maya@example.com"},
			},
		},
		{
			Title:        "Book club: December meetup",
			StartsInDays: 14,
			Hour:         19,
			Minute:       0,
			Capacity:     20,
		},
	}
	return append(append(base, Showcase()...), Scenarios()...)
}

// Run creates each event that does not exist yet and signs its people up. An
// event that already exists, matched by title, is left exactly as it is, so
// running the seed twice changes nothing and never re-adds someone who
// cancelled. now fixes the dates and is passed in so tests can control it.
func Run(ctx context.Context, store *registration.Store, events []Event, now time.Time) (Result, error) {
	var res Result

	conn, err := store.Pool().Acquire(ctx)
	if err != nil {
		return res, err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, lockID); err != nil {
		return res, err
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, lockID)
	}()

	for _, ev := range events {
		exists, err := titleExists(ctx, store.Pool(), ev.Title)
		if err != nil {
			return res, err
		}
		if exists {
			res.Skipped = append(res.Skipped, ev.Title)
			continue
		}

		startsAt := ev.StartsAt(now)
		if startsAt.Before(now) {
			// Signing up for a started event is rejected, so create it at a
			// temporary future time, sign everybody up, then move it to its
			// real past time.
			startsAt = now.Add(time.Hour)
		}

		created, err := store.CreateEvent(ctx, ev.Title, startsAt, ev.Capacity, createOptions(ev, now, startsAt))
		if err != nil {
			return res, fmt.Errorf("create %q: %w", ev.Title, err)
		}
		for i, p := range ev.People {
			if _, err := store.Book(ctx, created.ID, ev.booking(i, p)); err != nil {
				return res, fmt.Errorf("sign up %s for %q: %w", p.Email, ev.Title, err)
			}
		}
		for i, seat := range ev.WaitFor {
			p := crowd(len(demoNames)-1-i, 1)[0]
			req := registration.BookingRequest{Name: p.Name, Email: p.Email, Seat: seat}
			if _, err := store.Book(ctx, created.ID, req); err != nil {
				return res, fmt.Errorf("wait for %s of %q: %w", seat, ev.Title, err)
			}
		}
		if real := ev.StartsAt(now); real.Before(now) {
			if _, err := store.UpdateEvent(ctx, created.ID, registration.EventPatch{StartsAt: &real}); err != nil {
				return res, fmt.Errorf("set past start for %q: %w", ev.Title, err)
			}
		}
		res.Created = append(res.Created, ev.Title)
	}
	return res, nil
}

// createOptions maps an event's kind and layout onto the store's create
// options.
func createOptions(ev Event, now, startsAt time.Time) registration.CreateOptions {
	opts := registration.CreateOptions{
		Template: ev.Template, Series: ev.Series, Venue: ev.Venue, PriceMinor: ev.PriceMinor,
	}
	if ev.ClosesHoursBefore > 0 {
		closes := startsAt.Add(-time.Duration(ev.ClosesHoursBefore) * time.Hour)
		opts.BookingOpensAt, opts.BookingClosesAt = &now, &closes
	}
	if ev.General {
		opts.Kind = registration.KindGeneral
		return opts
	}
	if ev.Seating != nil {
		opts.Kind = registration.KindSeated
		seatsPerRow := ev.Seating.PerRow
		labels := ev.Seating.Labels
		aisleAfter := ev.Seating.AisleAfter
		opts.SeatsPerRow = &seatsPerRow
		opts.RowLabels = &labels
		opts.AisleAfter = &aisleAfter
	}
	return opts
}

func titleExists(ctx context.Context, pool *pgxpool.Pool, title string) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM events WHERE title = $1)`, title).Scan(&exists)
	return exists, err
}
