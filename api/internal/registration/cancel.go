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
	if _, err := LockEvent(ctx, tx, eventID); err != nil {
		return nil, false, err
	}

	reg, err := fetchRegistrationForUpdateTx(ctx, tx, id)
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
		cur, err := fetchRegistrationTx(ctx, tx, id)
		if err != nil {
			return nil, false, err
		}
		return cur, false, nil
	}
	reg.Status = Cancelled
	reg.CancelledAt = &now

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

// PromoteNext is the seat.released step. It takes the first waitlisted
// registration, moves it waitlisted -> promoted -> confirmed, enqueues
// registration.promoted, and returns whether a seat was awarded.
func (s *Store) PromoteNext(ctx context.Context, eventID int64) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ev, err := fetchEventForUpdate(ctx, tx, eventID)
	if err != nil {
		if errors.Is(err, ErrEventNotFound) {
			slog.Info("seat.released: event not found, leaving seat open", "event_id", eventID)
			return false, nil
		}
		return false, err
	}
	if ev.StartsAt.Before(s.nowFn()) {
		slog.Info("seat.released: event is in the past, leaving seat open", "event_id", eventID)
		return false, nil
	}

	confirmed, err := countStatusTx(ctx, tx, eventID, Confirmed)
	if err != nil {
		return false, err
	}
	if confirmed >= ev.Capacity {
		slog.Info("seat.released: no free seat available", "event_id", eventID, "confirmed", confirmed, "capacity", ev.Capacity)
		return false, nil
	}

	reg, err := takeFirstWaitlistedTx(ctx, tx, eventID)
	if err != nil {
		if errors.Is(err, ErrNoWaitlisted) {
			slog.Info("seat.released: waitlist empty, leaving seat open", "event_id", eventID)
			return false, nil
		}
		return false, err
	}

	applied, err := promoteRegistrationTx(ctx, tx, reg)
	if err != nil {
		return false, err
	}
	if !applied {
		return false, nil
	}

	if s.enqueue != nil {
		if err := s.enqueue(ctx, tx, PromotedJobArgs{
			RegistrationID: reg.ID,
			EventID:        reg.EventID,
			Name:           reg.Name,
			Email:          reg.Email,
		}); err != nil {
			return false, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

// takeFirstWaitlistedTx takes the earliest waitlisted registration by
// created_at, skipping rows already locked by another worker.
func takeFirstWaitlistedTx(ctx context.Context, tx pgx.Tx, eventID int64) (*Registration, error) {
	var reg Registration
	err := tx.QueryRow(ctx, `
		SELECT id, event_id, name, email, status, created_at, cancelled_at
		FROM registrations
		WHERE event_id = $1 AND status = $2
		ORDER BY created_at ASC, id ASC
		FOR UPDATE SKIP LOCKED
		LIMIT 1`, eventID, Waitlisted).
		Scan(&reg.ID, &reg.EventID, &reg.Name, &reg.Email, &reg.Status, &reg.CreatedAt, &reg.CancelledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoWaitlisted
	}
	return &reg, err
}

// promoteRegistrationTx moves waitlisted -> promoted -> confirmed.
func promoteRegistrationTx(ctx context.Context, tx pgx.Tx, reg *Registration) (bool, error) {
	if !CanTransition(Waitlisted, Promoted) || !CanTransition(Promoted, Confirmed) {
		return false, fmt.Errorf("registration %d: cannot promote", reg.ID)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE registrations SET status = $2
		WHERE id = $1 AND status = $3`, reg.ID, Promoted, Waitlisted)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, nil // already applied; idempotent no-op
	}
	tag, err = tx.Exec(ctx, `
		UPDATE registrations SET status = $2
		WHERE id = $1 AND status = $3`, reg.ID, Confirmed, Promoted)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, fmt.Errorf("registration %d: promotion stuck at %s", reg.ID, Promoted)
	}
	reg.Status = Confirmed
	return true, nil
}
