package registration

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Registration returns a registration by id, including its waitlist position
// when waitlisted.
func (s *Store) Registration(ctx context.Context, id int64) (*Registration, error) {
	reg, err := s.fetchRegistrationTx(ctx, s.pool, id)
	if err != nil {
		return nil, err
	}
	if reg.Status == Waitlisted {
		pos, err := waitlistPositionTx(ctx, s.pool, reg)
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

// registrationColumns lists the registration columns every read returns, in
// scan order.
const registrationColumns = `id, event_id, name, email, status, seat, wanted_seat, answers,
	price_minor, discount_minor, created_at, cancelled_at`

func scanRegistration(row pgx.Row) (*Registration, error) {
	var reg Registration
	err := row.Scan(&reg.ID, &reg.EventID, &reg.Name, &reg.Email, &reg.Status, &reg.Seat, &reg.WantedSeat,
		&reg.Answers, &reg.PriceMinor, &reg.DiscountMinor, &reg.CreatedAt, &reg.CancelledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRegistrationNotFound
	}
	if err != nil {
		return nil, err
	}
	return &reg, nil
}

// ownRegistration limits a registration query to the store's tenant, passed as $2.
const ownRegistration = `($2 = 0 OR EXISTS (SELECT 1 FROM events e WHERE e.id = event_id AND e.tenant_id = $2))`

func (s *Store) fetchRegistrationTx(ctx context.Context, q pgxRunner, id int64) (*Registration, error) {
	return scanRegistration(q.QueryRow(ctx, `SELECT `+registrationColumns+` FROM registrations
		WHERE id = $1 AND `+ownRegistration, id, s.tenant))
}

func (s *Store) fetchRegistrationForUpdateTx(ctx context.Context, tx pgx.Tx, id int64) (*Registration, error) {
	return scanRegistration(tx.QueryRow(ctx, `SELECT `+registrationColumns+` FROM registrations
		WHERE id = $1 AND `+ownRegistration+` FOR UPDATE`, id, s.tenant))
}

// waitlistPositionTx counts the people ahead of a waitlisted registration. When
// every seat has its own line, only that line counts.
func waitlistPositionTx(ctx context.Context, q pgxRunner, reg *Registration) (int, error) {
	var pos int
	err := q.QueryRow(ctx, `
		SELECT count(*) + 1
		FROM registrations r JOIN events e ON e.id = r.event_id
		WHERE r.event_id = $1 AND r.status = 'waitlisted'
		  AND (r.created_at, r.id) < ($2, $3)
		  AND (e.rules->>'conflict' <> 'seat_line' OR r.wanted_seat IS NOT DISTINCT FROM $4)`,
		reg.EventID, reg.CreatedAt, reg.ID, reg.WantedSeat).Scan(&pos)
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
