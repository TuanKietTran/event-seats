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

// BookingRequest is one booking of one place.
type BookingRequest struct {
	Name  string
	Email string
	// HoldToken books the seat held with CreateSeatHold.
	HoldToken string
	// Seat asks for one seat without holding it first; when it is gone the
	// booking waits for it if the event keeps a waitlist. Empty means any.
	Seat    string
	Voucher string
	Answers Answers
}

// Signup books any place for name.
func (s *Store) Signup(ctx context.Context, eventID int64, name, email string) (*Registration, error) {
	return s.Book(ctx, eventID, BookingRequest{Name: name, Email: email})
}

// Book runs the signup saga in one transaction: check the event is open and the
// person may book, check the answers and the voucher, then the pivot, which
// confirms a place or puts the person in line. The notification job is an
// outbox entry of the very same transaction.
//
// A booking for a past event or over the per-person limit is recorded as
// rejected; every other refusal leaves no trace.
func (s *Store) Book(ctx context.Context, eventID int64, req BookingRequest) (*Registration, error) {
	name, email, err := validateSignupInput(req.Name, req.Email)
	if err != nil {
		return nil, err
	}
	if req.HoldToken != "" && req.Seat != "" {
		return nil, fmt.Errorf("%w: send hold_token or seat, not both", ErrInvalidInput)
	}
	token, tokenHash, err := newAccessToken()
	if err != nil {
		return nil, err
	}

	reg := &Registration{EventID: eventID, Name: name, Email: email, Status: Requested}
	var refused error // committed together with the rejected registration
	err = s.withEvent(ctx, eventID, func(tx pgx.Tx, ev Event) error {
		reg.PriceMinor = ev.PriceMinor
		// The time is taken under the event lock. now() would be when the
		// transaction began, and somebody who began earlier but got the lock
		// later would overtake people already in line.
		err := tx.QueryRow(ctx, `
			INSERT INTO registrations (event_id, name, email, status, access_token_hash, price_minor, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, clock_timestamp())
			RETURNING id, created_at`, eventID, name, email, Requested, tokenHash, ev.PriceMinor).
			Scan(&reg.ID, &reg.CreatedAt)
		if err != nil {
			return err
		}

		if refused, err = s.mayBookTx(ctx, tx, ev, email); err != nil {
			return err
		}
		if refused != nil {
			reg.Status = Rejected
			return moveRequestedTx(ctx, tx, reg)
		}
		// A hold made while booking was open may still be checked out.
		if err := ev.checkOpen(s.nowFn()); err != nil && req.HoldToken == "" {
			return err
		}

		if reg.Answers, err = validateAnswers(ev.FlowSteps, req.Answers); err != nil {
			return err
		}
		if err := s.allocateTx(ctx, tx, ev, reg, req); err != nil {
			return err
		}
		// Last, so the voucher row is locked as briefly as possible.
		if reg.DiscountMinor, err = s.redeemTx(ctx, tx, ev, reg.ID, req.Voucher, email); err != nil {
			return err
		}
		if err := moveRequestedTx(ctx, tx, reg); err != nil {
			return err
		}
		if reg.Status == Waitlisted {
			pos, err := waitlistPositionTx(ctx, tx, reg)
			if err != nil {
				return err
			}
			reg.WaitlistPosition = &pos
		}
		if s.enqueue == nil {
			return nil
		}
		return s.enqueue(ctx, tx, NotifyJobArgs{RegistrationID: reg.ID, EventID: ev.ID, Name: name, Email: email})
	})
	if err != nil {
		return nil, err
	}
	if refused != nil {
		return reg, refused
	}
	reg.AccessToken = token
	return reg, nil
}

// mayBookTx returns why this person cannot book ev at all, if so.
func (s *Store) mayBookTx(ctx context.Context, tx pgx.Tx, ev Event, email string) (refused, err error) {
	if ev.StartsAt.Before(s.nowFn()) {
		return fmt.Errorf("%w: %s", ErrPastEvent, ev.Title), nil
	}
	var active int
	err = tx.QueryRow(ctx, `
		SELECT count(*) FROM registrations
		WHERE event_id = $1 AND lower(email) = lower($2)
		  AND status IN ('confirmed', 'waitlisted', 'promoted')`, ev.ID, email).Scan(&active)
	switch {
	case err != nil || active < ev.Rules.MaxPerPerson:
		return nil, err
	case ev.Rules.MaxPerPerson == 1:
		return ErrDuplicateEmail, nil
	default:
		return fmt.Errorf("%w: at most %d per person", ErrPersonLimit, ev.Rules.MaxPerPerson), nil
	}
}

// allocateTx is the pivot of the saga: it sets reg's status and seat.
func (s *Store) allocateTx(ctx context.Context, tx pgx.Tx, ev Event, reg *Registration, req BookingRequest) error {
	if req.HoldToken != "" {
		seat, err := s.claimSeatHoldTx(ctx, tx, ev.ID, req.HoldToken)
		if err != nil {
			return err
		}
		reg.Status, reg.Seat = Confirmed, &seat
		return nil
	}

	wanted := strings.TrimSpace(req.Seat)
	if wanted != "" {
		if ev.Rules.SeatChoice != SeatPick {
			return fmt.Errorf("%w: this event does not let people pick seats", ErrInvalidInput)
		}
		if _, err := seatIndex(wanted, ev); err != nil {
			return err
		}
	}
	if _, err := s.dropExpiredHoldsTx(ctx, tx, ev); err != nil {
		return err
	}
	a, err := available(ctx, tx, ev, s.nowFn())
	if err != nil {
		return err
	}
	l, err := waitingLine(ctx, tx, ev.ID)
	if err != nil {
		return err
	}
	seat, wait, err := place(ev, a, l, wanted)
	if err != nil {
		return err
	}
	reg.Status, reg.Seat = Confirmed, seat
	if wait {
		reg.Status = Waitlisted
		if wanted != "" {
			reg.WantedSeat = &wanted
		}
	}
	return nil
}

func isUniqueViolation(err error) bool { return isPgCode(err, "23505") }

func isPgCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

// moveRequestedTx writes the outcome of the saga: requested -> reg.Status with
// everything decided on the way.
func moveRequestedTx(ctx context.Context, tx pgx.Tx, reg *Registration) error {
	if !CanTransition(Requested, reg.Status) {
		return fmt.Errorf("registration %d: cannot go %s -> %s", reg.ID, Requested, reg.Status)
	}
	answers := reg.Answers
	if answers == nil {
		answers = Answers{}
	}
	tag, err := tx.Exec(ctx, `
		UPDATE registrations
		SET status = $2, seat = $4, wanted_seat = $5, answers = $6, discount_minor = $7
		WHERE id = $1 AND status = $3`,
		reg.ID, reg.Status, Requested, reg.Seat, reg.WantedSeat, answers, reg.DiscountMinor)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("registration %d: seat step %s not applied", reg.ID, reg.Status)
	}
	return nil
}
