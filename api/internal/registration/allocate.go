package registration

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// This file decides who gets a place. Everything here runs under the event row
// lock (lockEvent), which is what makes "first" well defined.

// availability is what an event has to give away right now.
type availability struct {
	places int             // places that are neither booked nor held
	gone   map[string]bool // booked or held seats; nil for a general event
}

// available counts the free places of ev. Live holds count as gone.
func available(ctx context.Context, q pgxRunner, ev Event, now time.Time) (availability, error) {
	var booked, held int
	var gone []string
	err := q.QueryRow(ctx, `
		WITH b AS (SELECT seat FROM registrations WHERE event_id = $1 AND status IN ('confirmed', 'promoted')),
		     h AS (SELECT seat FROM seat_holds WHERE event_id = $1 AND expires_at > $2)
		SELECT (SELECT count(*) FROM b), (SELECT count(*) FROM h),
		       ARRAY(SELECT seat FROM b WHERE seat IS NOT NULL UNION SELECT seat FROM h)`,
		ev.ID, now).Scan(&booked, &held, &gone)
	if err != nil {
		return availability{}, err
	}
	a := availability{places: max(0, ev.Capacity-booked-held)}
	if ev.Kind == KindSeated {
		a.gone = make(map[string]bool, len(gone))
		for _, seat := range gone {
			a.gone[seat] = true
		}
	}
	return a, nil
}

// free reports whether seat can be given out.
func (a availability) free(seat string) bool { return a.places > 0 && !a.gone[seat] }

// freeSeats lists the free seats of a seated event from the front row back.
func (a availability) freeSeats(ev Event) []string {
	var out []string
	for n := 1; n <= ev.Capacity && len(out) < a.places; n++ {
		if seat := seatLabel(n, ev); !a.gone[seat] {
			out = append(out, seat)
		}
	}
	return out
}

func (a *availability) take(seat *string) {
	a.places--
	if seat != nil {
		a.gone[*seat] = true
	}
}

// line is the waitlist of an event, counted by the seat people wait for. The
// empty key is people who take any seat.
type line map[string]int

func waitingLine(ctx context.Context, tx pgx.Tx, eventID int64) (line, error) {
	rows, err := tx.Query(ctx, `
		SELECT COALESCE(wanted_seat, ''), count(*) FROM registrations
		WHERE event_id = $1 AND status = $2 GROUP BY 1`, eventID, Waitlisted)
	if err != nil {
		return nil, err
	}
	out := line{}
	var seat string
	var n int
	_, err = pgx.ForEachRow(rows, []any{&seat, &n}, func() error {
		out[seat] = n
		return nil
	})
	return out, err
}

// ahead reports whether somebody already waiting has a better claim to seat
// than a newcomer. An empty seat asks about the event as a whole.
func (l line) ahead(ev Event, seat string) bool {
	if ev.Rules.Conflict == ConflictSeatLine && seat != "" {
		return l[seat] > 0 || l[""] > 0
	}
	return len(l) > 0
}

// place decides what a newcomer without a hold gets: a seat (nil for a general
// event) or a place in line. wanted is empty when any seat will do.
func place(ev Event, a availability, l line, wanted string) (seat *string, wait bool, err error) {
	if ev.Kind == KindGeneral {
		if a.places > 0 && !l.ahead(ev, "") {
			return nil, false, nil
		}
		return nil, true, soldOut(ev)
	}

	if wanted != "" {
		if a.free(wanted) && !l.ahead(ev, wanted) {
			return &wanted, false, nil
		}
		// With one line per event, waiting only makes sense once nothing
		// else is free: otherwise the booker should pick another seat.
		if ev.Rules.Conflict != ConflictSeatLine && a.places > 0 && !l.ahead(ev, "") {
			return nil, false, ErrSeatTaken
		}
		return nil, true, soldOut(ev)
	}

	for _, seat := range a.freeSeats(ev) {
		if !l.ahead(ev, seat) {
			return &seat, false, nil
		}
	}
	return nil, true, soldOut(ev)
}

func soldOut(ev Event) error {
	if ev.Rules.Conflict == ConflictNoLine {
		return ErrNoSeats
	}
	return nil
}

// settleTx hands free places to waiting people, at most limit of them, by the
// event's conflict rule, and enqueues a registration.promoted job for each. It
// is the only way off the waitlist: cancellations, released and expired holds
// and added capacity all end up here.
func (s *Store) settleTx(ctx context.Context, tx pgx.Tx, ev Event, limit int) (int, error) {
	now := s.nowFn()
	if ev.StartsAt.Before(now) {
		return 0, nil
	}
	a, err := available(ctx, tx, ev, now)
	if err != nil {
		return 0, err
	}
	promoted := 0
	for promoted < limit && a.places > 0 {
		reg, seat, err := nextInLine(ctx, tx, ev, a)
		if errors.Is(err, ErrNoWaitlisted) {
			break
		}
		if err != nil {
			return promoted, err
		}
		if err := promoteTx(ctx, tx, reg, seat); err != nil {
			return promoted, err
		}
		a.take(seat)
		promoted++
		if s.enqueue != nil {
			if err := s.enqueue(ctx, tx, PromotedJobArgs{
				RegistrationID: reg.ID, EventID: ev.ID, Name: reg.Name, Email: reg.Email,
			}); err != nil {
				return promoted, err
			}
		}
	}
	return promoted, nil
}

// nextInLine picks who gets the next free place, and which seat.
func nextInLine(ctx context.Context, tx pgx.Tx, ev Event, a availability) (*Registration, *string, error) {
	const first = `SELECT ` + registrationColumns + ` FROM registrations
		WHERE event_id = $1 AND status = 'waitlisted'`
	const order = ` ORDER BY created_at, id LIMIT 1 FOR UPDATE`

	if ev.Kind == KindGeneral {
		reg, err := scanWaiting(tx.QueryRow(ctx, first+order, ev.ID))
		return reg, nil, err
	}
	free := a.freeSeats(ev)
	if len(free) == 0 {
		return nil, nil, ErrNoWaitlisted
	}
	if ev.Rules.Conflict == ConflictSeatLine {
		reg, err := scanWaiting(tx.QueryRow(ctx, first+` AND wanted_seat = ANY($2)`+order, ev.ID, free))
		if err == nil {
			return reg, reg.WantedSeat, nil
		}
		if !errors.Is(err, ErrNoWaitlisted) {
			return nil, nil, err
		}
		reg, err = scanWaiting(tx.QueryRow(ctx, first+` AND wanted_seat IS NULL`+order, ev.ID))
		return reg, &free[0], err
	}
	reg, err := scanWaiting(tx.QueryRow(ctx, first+order, ev.ID))
	if err != nil {
		return nil, nil, err
	}
	if reg.WantedSeat != nil && slices.Contains(free, *reg.WantedSeat) {
		return reg, reg.WantedSeat, nil
	}
	return reg, &free[0], nil
}

func scanWaiting(row pgx.Row) (*Registration, error) {
	reg, err := scanRegistration(row)
	if errors.Is(err, ErrRegistrationNotFound) {
		return nil, ErrNoWaitlisted
	}
	return reg, err
}

// promoteTx moves waitlisted -> promoted -> confirmed on the given seat.
func promoteTx(ctx context.Context, tx pgx.Tx, reg *Registration, seat *string) error {
	for _, step := range [][2]Status{{Waitlisted, Promoted}, {Promoted, Confirmed}} {
		if !CanTransition(step[0], step[1]) {
			return fmt.Errorf("registration %d: cannot go %s -> %s", reg.ID, step[0], step[1])
		}
		tag, err := tx.Exec(ctx, `
			UPDATE registrations SET status = $2, seat = $4
			WHERE id = $1 AND status = $3`, reg.ID, step[1], step[0], seat)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("registration %d: %s step not applied", reg.ID, step[1])
		}
	}
	reg.Status, reg.Seat = Confirmed, seat
	return nil
}

// dropExpiredHoldsTx removes the expired holds of ev and offers their seats to
// the waitlist before anyone new can take them.
func (s *Store) dropExpiredHoldsTx(ctx context.Context, tx pgx.Tx, ev Event) (int, error) {
	tag, err := tx.Exec(ctx, `DELETE FROM seat_holds WHERE event_id = $1 AND expires_at <= $2`, ev.ID, s.nowFn())
	if err != nil || tag.RowsAffected() == 0 {
		return 0, err
	}
	return s.settleTx(ctx, tx, ev, int(tag.RowsAffected()))
}

// SweepHolds drops every expired hold and hands the seats on. It is safe to run
// on several replicas at once; it returns how many people got a seat.
func (s *Store) SweepHolds(ctx context.Context) (int, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT event_id FROM seat_holds WHERE expires_at <= $1`, s.nowFn())
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return 0, err
	}
	total := 0
	for _, id := range ids {
		err := s.withEvent(ctx, id, func(tx pgx.Tx, ev Event) error {
			n, err := s.dropExpiredHoldsTx(ctx, tx, ev)
			total += n
			return err
		})
		if err != nil && !errors.Is(err, ErrEventNotFound) {
			return total, err
		}
	}
	return total, nil
}

// withEvent runs fn in a transaction that holds the event row lock.
func (s *Store) withEvent(ctx context.Context, eventID int64, fn func(pgx.Tx, Event) error) error {
	leave, err := s.enter(ctx, eventID)
	if err != nil {
		return err
	}
	defer leave()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ev, err := s.lockEvent(ctx, tx, eventID)
		if err != nil {
			return err
		}
		return fn(tx, ev)
	})
}
