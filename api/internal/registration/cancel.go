package registration

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
)

// Cancel cancels a confirmed or waitlisted registration and, when a confirmed
// seat was released, enqueues seat.released inside the same transaction.
// Already-cancelled registrations are a no-op returning changed=false.
func (s *Store) Cancel(ctx context.Context, id int64) (*Registration, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	reg, changed, err := s.cancelTx(ctx, tx, id)
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return reg, changed, nil
}

// cancelTx is Cancel inside a caller-owned transaction, so the cancel-link
// confirm can consume its token and cancel atomically.
func (s *Store) cancelTx(ctx context.Context, tx pgx.Tx, id int64) (*Registration, bool, error) {

	var eventID int64
	err := tx.QueryRow(ctx, `SELECT event_id FROM registrations WHERE id = $1`, id).Scan(&eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, ErrRegistrationNotFound
	}
	if err != nil {
		return nil, false, err
	}

	// Lock the event first to match Signup/PromoteNext lock ordering.
	if _, err := s.lockEvent(ctx, tx, eventID); errors.Is(err, ErrEventNotFound) {
		return nil, false, ErrRegistrationNotFound // another tenant's
	} else if err != nil {
		return nil, false, err
	}

	reg, err := s.fetchRegistrationForUpdateTx(ctx, tx, id)
	if err != nil {
		return nil, false, err
	}

	if reg.Status == Cancelled {
		return reg, false, nil
	}
	if !CanTransition(reg.Status, Cancelled) {
		return nil, false, fmt.Errorf("%w: registration %d cannot cancel from %s", ErrInvalidTransition, id, reg.Status)
	}

	wasConfirmed := reg.Status == Confirmed
	now := s.nowFn()
	tag, err := tx.Exec(ctx, `
		UPDATE registrations
		SET status = $2, cancelled_at = $3
		WHERE id = $1 AND status = $4`, id, Cancelled, now, reg.Status)
	if err != nil {
		return nil, false, err
	}
	if tag.RowsAffected() == 0 {
		// Another transaction changed it first; return current state.
		cur, err := s.fetchRegistrationTx(ctx, tx, id)
		if err != nil {
			return nil, false, err
		}
		return cur, false, nil
	}
	reg.Status = Cancelled
	reg.CancelledAt = &now

	// A cancelled booking gives its voucher use back.
	if _, err := tx.Exec(ctx, `
		UPDATE voucher_redemptions SET released_at = $2
		WHERE registration_id = $1 AND released_at IS NULL`, id, now); err != nil {
		return nil, false, err
	}

	// Outbox: only a released confirmed seat needs a successor.
	if wasConfirmed && s.enqueue != nil {
		if err := s.enqueue(ctx, tx, SeatReleasedJobArgs{
			RegistrationID: reg.ID,
			EventID:        reg.EventID,
		}); err != nil {
			return nil, false, err
		}
	}

	return reg, true, nil
}

// PromoteNext is the seat.released step: it gives one free place to the next
// person the event's conflict rule picks and reports whether anyone got it.
func (s *Store) PromoteNext(ctx context.Context, eventID int64) (bool, error) {
	promoted := 0
	err := s.withEvent(ctx, eventID, func(tx pgx.Tx, ev Event) error {
		var err error
		promoted, err = s.settleTx(ctx, tx, ev, 1)
		return err
	})
	if errors.Is(err, ErrEventNotFound) {
		slog.Info("seat.released: event not found, leaving seat open", "event_id", eventID)
		return false, nil
	}
	return promoted > 0 && err == nil, err
}
