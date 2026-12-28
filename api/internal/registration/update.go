package registration

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// UpdateEvent applies a partial update to an event in one transaction. The
// event row is locked first, matching the order Book and Cancel use, so a
// concurrent booking, cancel or second update cannot interleave. Places that
// become free by the edit go to waiting people inside this same transaction.
func (s *Store) UpdateEvent(ctx context.Context, eventID int64, patch EventPatch) (EventSummary, error) {
	if patch.Empty() {
		return EventSummary{}, fmt.Errorf("%w: send at least one field to update", ErrInvalidInput)
	}
	var out EventSummary
	err := s.withEvent(ctx, eventID, func(tx pgx.Tx, ev Event) error {
		if ev.StartsAt.Before(s.nowFn()) {
			return fmt.Errorf("%w: %s", ErrPastEvent, ev.Title)
		}
		next, err := patch.apply(ev)
		if err != nil {
			return err
		}
		// Only a new choice is checked: a look that is gone must not block
		// other edits.
		if patch.Look != nil {
			if err := s.checkLook(ctx, tx, next.Look); err != nil {
				return err
			}
		}
		confirmed, err := countStatusTx(ctx, tx, eventID, Confirmed)
		if err != nil {
			return err
		}
		if next.Capacity < confirmed {
			return fmt.Errorf("%w: %d seats are already confirmed", ErrCapacityBelowConfirmed, confirmed)
		}
		if err := s.checkSeatsKeptTx(ctx, tx, ev, next); err != nil {
			return err
		}

		err = tx.QueryRow(ctx, `
			UPDATE events
			SET title = $2, starts_at = $3, capacity = $4, seats_per_row = $5, row_labels = $6,
			    aisle_after = $7, flow_steps = $8, rules = $9, series = $10, venue = $11,
			    price_minor = $12, currency = $13, booking_opens_at = $14, booking_closes_at = $15,
			    look = $16
			WHERE id = $1
			RETURNING `+eventColumns,
			ev.ID, next.Title, next.StartsAt, next.Capacity, next.SeatsPerRow, next.RowLabels,
			next.AisleAfter, flowStepsParam(next.FlowSteps), next.Rules, next.Series, next.Venue,
			next.PriceMinor, next.Currency, next.BookingOpensAt, next.BookingClosesAt, next.Look,
		).Scan(eventFields(&out.Event)...)
		if err != nil {
			return err
		}

		promoted, err := s.settleTx(ctx, tx, out.Event, out.Capacity)
		if err != nil {
			return err
		}
		out.ConfirmedCount = confirmed + promoted
		out.WaitlistedCount, err = countStatusTx(ctx, tx, eventID, Waitlisted)
		out.IsPast = out.StartsAt.Before(s.nowFn())
		return err
	})
	if err != nil {
		return EventSummary{}, err
	}
	return out, nil
}

// apply returns ev with the patch on top. A field that is not sent keeps the
// value the event has.
func (p EventPatch) apply(ev Event) (Event, error) {
	if p.Title != nil {
		if ev.Title = strings.TrimSpace(*p.Title); ev.Title == "" {
			return ev, fmt.Errorf("%w: title cannot be empty", ErrInvalidInput)
		}
	}
	if p.StartsAt != nil {
		if p.StartsAt.IsZero() {
			return ev, fmt.Errorf("%w: starts_at is required", ErrInvalidInput)
		}
		ev.StartsAt = p.StartsAt.UTC()
	}
	if p.Capacity != nil {
		if ev.Capacity = *p.Capacity; ev.Capacity <= 0 {
			return ev, fmt.Errorf("%w: capacity must be greater than zero", ErrInvalidInput)
		}
	}
	if p.SeatsPerRow != nil {
		ev.SeatsPerRow = p.SeatsPerRow
	}
	if p.RowLabels != nil {
		ev.RowLabels = p.RowLabels
	}
	if p.AisleAfter != nil {
		ev.AisleAfter = p.AisleAfter
	}
	seating, err := resolveLayout(ev.Kind, ev.SeatsPerRow, ev.RowLabels, ev.AisleAfter)
	if err != nil {
		return ev, err
	}
	ev.SeatsPerRow, ev.RowLabels, ev.AisleAfter = seating.seatsPerRow, seating.rowLabels, seating.aisleAfter
	if p.FlowSteps != nil {
		ev.FlowSteps = *p.FlowSteps
	}
	if p.Rules != nil {
		ev.Rules = *p.Rules
	}
	if p.Series != nil {
		ev.Series = *p.Series
	}
	if p.Venue != nil {
		ev.Venue = *p.Venue
	}
	if p.PriceMinor != nil {
		ev.PriceMinor = *p.PriceMinor
	}
	if p.Currency != nil {
		ev.Currency = *p.Currency
	}
	if p.BookingOpensAt.Set {
		ev.BookingOpensAt = p.BookingOpensAt.Value
	}
	if p.BookingClosesAt.Set {
		ev.BookingClosesAt = p.BookingClosesAt.Value
	}
	if p.Look != nil {
		ev.Look = *p.Look
	}
	return ev, ev.normalize()
}

// checkSeatsKeptTx refuses an edit that would rename or remove a seat somebody
// has booked, holds or waits for: people have been told that label.
func (s *Store) checkSeatsKeptTx(ctx context.Context, tx pgx.Tx, ev, next Event) error {
	if ev.Kind != KindSeated {
		return nil
	}
	rows, err := tx.Query(ctx, `
		SELECT seat FROM registrations
		WHERE event_id = $1 AND seat IS NOT NULL AND status IN ('confirmed', 'promoted')
		UNION SELECT wanted_seat FROM registrations
		WHERE event_id = $1 AND wanted_seat IS NOT NULL AND status = 'waitlisted'
		UNION SELECT seat FROM seat_holds WHERE event_id = $1 AND expires_at > $2`, ev.ID, s.nowFn())
	if err != nil {
		return err
	}
	seats, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, seat := range seats {
		before, _ := seatIndex(seat, ev)
		after, err := seatIndex(seat, next)
		if err != nil || after != before {
			return fmt.Errorf("%w: the edit would move or remove seat %s", ErrSeatsAssigned, seat)
		}
	}
	return nil
}
