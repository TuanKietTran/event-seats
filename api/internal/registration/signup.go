package registration

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func validateSignupInput(name, email string) (string, string, error) {
	name = strings.TrimSpace(name)
	email = strings.TrimSpace(email)
	if name == "" {
		return "", "", fmt.Errorf("%w: name is required", ErrInvalidInput)
	}
	if email == "" {
		return "", "", fmt.Errorf("%w: email is required", ErrInvalidInput)
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || !strings.Contains(email, "@") {
		return "", "", fmt.Errorf("%w: email is invalid", ErrInvalidInput)
	}
	return name, email, nil
}

// Signup runs the signup saga in one transaction, without a seat hold.
func (s *Store) Signup(ctx context.Context, eventID int64, name, email string) (*Registration, error) {
	return s.signup(ctx, eventID, name, email, "")
}

// SignupWithHold runs the same saga while claiming a seat previously held via
// CreateSeatHold: the token is validated and the hold released in the very
// same transaction that confirms the registration on that seat. An empty
// token behaves exactly like Signup.
//
// ValidateEvent rejects an unknown or past event; the seat step is the pivot
// and is never rolled back; the notification job is an outbox entry of the
// very same transaction.
func (s *Store) SignupWithHold(ctx context.Context, eventID int64, name, email, holdToken string) (*Registration, error) {
	return s.signup(ctx, eventID, name, email, holdToken)
}

func (s *Store) signup(ctx context.Context, eventID int64, name, email, holdToken string) (*Registration, error) {
	name, email, err := validateSignupInput(name, email)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock the event row up front so capacity checks, duplicate checks, and
	// cancellations serialize cleanly without deadlocks.
	ev, err := LockEvent(ctx, tx, eventID)
	if err != nil {
		return nil, err
	}

	token, tokenHash, err := newAccessToken()
	if err != nil {
		return nil, err
	}
	reg := &Registration{EventID: eventID, Name: name, Email: email, Status: Requested}
	err = tx.QueryRow(ctx, `
		INSERT INTO registrations (event_id, name, email, status, access_token_hash)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at`, eventID, name, email, Requested, tokenHash).
		Scan(&reg.ID, &reg.CreatedAt)
	if err != nil {
		return nil, err
	}

	// ValidateEvent: past events reject the registration.
	if ev.StartsAt.Before(s.nowFn()) {
		if err := setStatusTx(ctx, tx, reg.ID, Rejected); err != nil {
			return nil, err
		}
		reg.Status = Rejected
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return reg, fmt.Errorf("%w: %s", ErrPastEvent, ev.Title)
	}

	// One active registration per email per event.
	hasActive, err := hasActiveEmailTx(ctx, tx, eventID, email)
	if err != nil {
		return nil, err
	}
	if hasActive {
		if err := setStatusTx(ctx, tx, reg.ID, Rejected); err != nil {
			return nil, err
		}
		reg.Status = Rejected
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return reg, ErrDuplicateEmail
	}

	// The pivot: either claim the pre-held seat or run the normal capacity
	// check. Never rolled back from here on.
	if holdToken != "" {
		seat, err := s.claimSeatHoldTx(ctx, tx, eventID, holdToken)
		if err != nil {
			return nil, err
		}
		if err := confirmWithSeatTx(ctx, tx, reg.ID, seat); err != nil {
			return nil, err
		}
		if err := ReleaseHoldTx(ctx, tx, holdToken); err != nil {
			return nil, err
		}
		reg.Status = Confirmed
		reg.Seat = &seat
	} else {
		status, err := reserveSeatTx(ctx, tx, reg.ID, ev)
		if err != nil {
			if isUniqueViolation(err) {
				return nil, ErrDuplicateEmail
			}
			return nil, err
		}
		reg.Status = status
	}

	if reg.Status == Waitlisted {
		pos, err := waitlistPositionTx(ctx, tx, reg.EventID, reg.CreatedAt, reg.ID)
		if err != nil {
			return nil, err
		}
		reg.WaitlistPosition = &pos
	}

	// Outbox: enqueue registration.notify inside the same transaction.
	if s.enqueue != nil {
		if err := s.enqueue(ctx, tx, NotifyJobArgs{
			RegistrationID: reg.ID,
			EventID:        ev.ID,
			Name:           name,
			Email:          email,
		}); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	reg.AccessToken = token
	return reg, nil
}

func hasActiveEmailTx(ctx context.Context, tx pgx.Tx, eventID int64, email string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM registrations
			WHERE event_id = $1
			  AND lower(email) = lower($2)
			  AND status IN ('confirmed', 'waitlisted', 'promoted')
		)`, eventID, email).Scan(&exists)
	return exists, err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// reserveSeatTx is the pivot of the signup saga. A new signup is confirmed
// directly only when there is a free seat AND nobody is waitlisted for the
// event; if anyone is waiting, the newcomer joins the end of the waitlist and
// the seat.released promotion job fills free seats first in first out.
func reserveSeatTx(ctx context.Context, tx pgx.Tx, id int64, ev Event) (Status, error) {
	confirmed, err := countStatusTx(ctx, tx, ev.ID, Confirmed)
	if err != nil {
		return "", err
	}
	if confirmed < ev.Capacity {
		waitlisted, err := countStatusTx(ctx, tx, ev.ID, Waitlisted)
		if err != nil {
			return "", err
		}
		if waitlisted == 0 {
			if err := setStatusTx(ctx, tx, id, Confirmed); err != nil {
				return "", err
			}
			return Confirmed, nil
		}
	}
	if err := setStatusTx(ctx, tx, id, Waitlisted); err != nil {
		return "", err
	}
	return Waitlisted, nil
}

// confirmWithSeatTx pins a registration to a seat and confirms it.
func confirmWithSeatTx(ctx context.Context, tx pgx.Tx, id int64, seat string) error {
	if !CanTransition(Requested, Confirmed) {
		return fmt.Errorf("registration %d: cannot go %s -> %s", id, Requested, Confirmed)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE registrations SET status = $2, seat = $3
		WHERE id = $1 AND status = $4`, id, Confirmed, seat, Requested)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrSeatTaken
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("registration %d: seat step %s not applied", id, Confirmed)
	}
	return nil
}

// setStatusTx applies a requested -> X transition to a transient registration.
func setStatusTx(ctx context.Context, tx pgx.Tx, id int64, to Status) error {
	if !CanTransition(Requested, to) {
		return fmt.Errorf("registration %d: cannot go %s -> %s", id, Requested, to)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE registrations SET status = $2
		WHERE id = $1 AND status = $3`, id, to, Requested)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("registration %d: seat step %s not applied", id, to)
	}
	return nil
}
