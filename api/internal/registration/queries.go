package registration

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Registration returns a registration by id, including its waitlist position
// when waitlisted.
func (s *Store) Registration(ctx context.Context, id int64) (*Registration, error) {
	reg, err := fetchRegistrationTx(ctx, s.pool, id)
	if err != nil {
		return nil, err
	}
	if reg.Status == Waitlisted {
		pos, err := waitlistPositionTx(ctx, s.pool, reg.EventID, reg.CreatedAt, reg.ID)
		if err != nil {
			return nil, err
		}
		reg.WaitlistPosition = &pos
	}
	return reg, nil
}

// WaitlistedCount counts waitlisted registrations for an event.
func (s *Store) WaitlistedCount(ctx context.Context, eventID int64) (int, error) {
	return countStatusTx(ctx, s.pool, eventID, Waitlisted)
}

func fetchRegistrationTx(ctx context.Context, q pgxRunner, id int64) (*Registration, error) {
	var reg Registration
	err := q.QueryRow(ctx, `
		SELECT id, event_id, name, email, status, created_at, cancelled_at
		FROM registrations WHERE id = $1`, id).
		Scan(&reg.ID, &reg.EventID, &reg.Name, &reg.Email, &reg.Status, &reg.CreatedAt, &reg.CancelledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRegistrationNotFound
	}
	if err != nil {
		return nil, err
	}
	return &reg, nil
}

func fetchRegistrationForUpdateTx(ctx context.Context, tx pgx.Tx, id int64) (*Registration, error) {
	var reg Registration
	err := tx.QueryRow(ctx, `
		SELECT id, event_id, name, email, status, created_at, cancelled_at
		FROM registrations WHERE id = $1
		FOR UPDATE`, id).
		Scan(&reg.ID, &reg.EventID, &reg.Name, &reg.Email, &reg.Status, &reg.CreatedAt, &reg.CancelledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRegistrationNotFound
	}
	if err != nil {
		return nil, err
	}
	return &reg, nil
}

func waitlistPositionTx(ctx context.Context, q pgxRunner, eventID int64, createdAt time.Time, id int64) (int, error) {
	var pos int
	err := q.QueryRow(ctx, `
		SELECT count(*) + 1
		FROM registrations
		WHERE event_id = $1
		  AND status = $2
		  AND (created_at, id) < ($3, $4)`,
		eventID, Waitlisted, createdAt, id).Scan(&pos)
	return pos, err
}

func countStatusTx(ctx context.Context, q pgxRunner, eventID int64, status Status) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM registrations WHERE event_id = $1 AND status = $2`, eventID, status).
		Scan(&n)
	return n, err
}

type pgxRunner interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}
