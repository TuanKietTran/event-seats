package registration

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	// ErrSeatTaken means the seat is confirmed or actively held by someone
	// else (first come first served).
	ErrSeatTaken = errors.New("seat taken")
	// ErrNoSeats means confirmed registrations and active holds already fill
	// the event capacity.
	ErrNoSeats = errors.New("no seats left")
	// ErrHoldNotFound means the hold token is unknown, expired or already
	// released.
	ErrHoldNotFound = errors.New("hold not found")
)

// DefaultHoldTTL is how long a seat hold lives when HOLD_TTL is unset.
const DefaultHoldTTL = 10 * time.Minute

// SeatHold is a freshly created hold. HoldToken is the secret the client
// keeps; only its sha256 is stored in the database.
type SeatHold struct {
	Seat      string    `json:"seat"`
	ExpiresAt time.Time `json:"expires_at"`

	// HoldToken is deliberately not marshalled: it is returned once and
	// never read back from the store.
	HoldToken string `json:"-"`
}

var (
	letterSeatRe = regexp.MustCompile(`^([A-Z]+)([0-9]+)$`)
	numberSeatRe = regexp.MustCompile(`^([0-9]+)-([0-9]+)$`)
)

// seatIndex returns the 1-based confirmation-order position of a seat label
// on the given layout, or an error when the label does not exist. It mirrors
// web/src/features/events/layout.ts seatLabel in reverse.
func seatIndex(seat string, ev Event) (int, error) {
	seats := 1
	if ev.SeatsPerRow != nil {
		seats = *ev.SeatsPerRow
	}
	row, pos := -1, 0
	labels := RowLabels("")
	if ev.RowLabels != nil {
		labels = *ev.RowLabels
	}
	switch {
	case labels == RowLabelsNumbers:
		m := numberSeatRe.FindStringSubmatch(seat)
		if m == nil {
			return 0, fmt.Errorf("%w: %q is not a seat of this event", ErrInvalidInput, seat)
		}
		row, _ = strconv.Atoi(m[1])
		pos, _ = strconv.Atoi(m[2])
		if row < 1 {
			return 0, fmt.Errorf("%w: %q is not a seat of this event", ErrInvalidInput, seat)
		}
		row-- // row is 1-based here, seatIndex wants 0-based
	case labels == RowLabelsLetters:
		m := letterSeatRe.FindStringSubmatch(seat)
		if m == nil {
			return 0, fmt.Errorf("%w: %q is not a seat of this event", ErrInvalidInput, seat)
		}
		prefix, posStr := m[1], m[2]
		if len(prefix) == 1 {
			row = int(prefix[0] - 'A')
		} else {
			n, err := strconv.Atoi(prefix)
			if err != nil || n < 1 {
				return 0, fmt.Errorf("%w: %q is not a seat of this event", ErrInvalidInput, seat)
			}
			row = n - 1
		}
		pos, _ = strconv.Atoi(posStr)
	default:
		return 0, fmt.Errorf("%w: event has no seat layout", ErrInvalidInput)
	}
	if row < 0 || pos < 1 || pos > seats {
		return 0, fmt.Errorf("%w: %q is not a seat of this event", ErrInvalidInput, seat)
	}
	return row*seats + pos, nil
}

// seatHash derives the stored hash of a hold token.
func seatHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// effectiveHoldTTL is the configured hold lifetime; zero means the default.
func (s *Store) effectiveHoldTTL() time.Duration {
	if s.holdTTL > 0 {
		return s.holdTTL
	}
	return DefaultHoldTTL
}

// CreateSeatHold locks a seat of a seated event for the caller in one
// transaction: expired holds of the event are cleaned up first, then the seat
// is validated against the layout and capacity, then the hold is inserted
// under the event row lock. It returns the one-time hold token.
func (s *Store) CreateSeatHold(ctx context.Context, eventID int64, seat string) (*SeatHold, error) {
	seat = strings.TrimSpace(seat)
	if seat == "" {
		return nil, fmt.Errorf("%w: seat is required", ErrInvalidInput)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The event row lock serializes holds, signups and promotions so two
	// people can never win the same seat.
	ev, err := LockEvent(ctx, tx, eventID)
	if err != nil {
		return nil, err
	}
	if ev.Kind != KindSeated {
		return nil, fmt.Errorf("%w: general events have no seat holds", ErrInvalidInput)
	}

	now := s.nowFn()
	if _, err := tx.Exec(ctx, `
		DELETE FROM seat_holds WHERE event_id = $1 AND expires_at <= $2`,
		eventID, now); err != nil {
		return nil, err
	}

	idx, err := seatIndex(seat, ev)
	if err != nil {
		return nil, err
	}
	if idx > ev.Capacity {
		return nil, fmt.Errorf("%w: %q does not exist on this event", ErrInvalidInput, seat)
	}

	var taken bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM registrations
			WHERE event_id = $1 AND seat = $2
			  AND status IN ('confirmed', 'promoted')
		)`, eventID, seat).Scan(&taken)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrSeatTaken
	}

	var free int
	err = tx.QueryRow(ctx, `
		SELECT $3 - (
			(SELECT COUNT(*) FROM registrations
			 WHERE event_id = $1 AND status IN ('confirmed', 'promoted'))
			+ (SELECT COUNT(*) FROM seat_holds
			    WHERE event_id = $1 AND expires_at > $2)
		)`, eventID, now, ev.Capacity).Scan(&free)
	if err != nil {
		return nil, err
	}
	if free <= 0 {
		return nil, ErrNoSeats
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(tokenBytes)
	expiresAt := now.Add(s.effectiveHoldTTL())

	var stored time.Time
	err = tx.QueryRow(ctx, `
		INSERT INTO seat_holds (event_id, seat, holder_hash, expires_at)
		VALUES ($1, $2, $3, $4)
		RETURNING expires_at`,
		eventID, seat, seatHash(token), expiresAt).Scan(&stored)
	if err != nil {
		if isUniqueViolation(err) {
			// Lost a race despite the event lock; treat as taken.
			return nil, ErrSeatTaken
		}
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &SeatHold{Seat: seat, ExpiresAt: stored, HoldToken: token}, nil
}

// ReleaseSeatHold deletes the hold identified by the token and returns its
// seat. An unknown, already released or expired token is ErrHoldNotFound.
func (s *Store) ReleaseSeatHold(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", ErrHoldNotFound
	}
	var seat string
	err := s.pool.QueryRow(ctx, `
		DELETE FROM seat_holds
		WHERE holder_hash = $1 AND expires_at > now()
		RETURNING seat`, seatHash(token)).Scan(&seat)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrHoldNotFound
	}
	if err != nil {
		return "", err
	}
	return seat, nil
}

// ClaimSeatHold returns the seat held by the token, but only if the hold is
// still live and belongs to the given event. It is used inside the signup
// transaction to bind the held seat to the registration.
func (s *Store) claimSeatHoldTx(ctx context.Context, tx pgx.Tx, eventID int64, token string) (string, error) {
	if token == "" {
		return "", ErrHoldNotFound
	}
	var seat string
	err := tx.QueryRow(ctx, `
		SELECT seat FROM seat_holds
		WHERE holder_hash = $1 AND event_id = $2 AND expires_at > now()`,
		seatHash(token), eventID).Scan(&seat)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrHoldNotFound
	}
	if err != nil {
		return "", err
	}
	return seat, nil
}

// ReleaseHoldTx deletes the hold row for the token within the given
// transaction. It tolerates an already-expired or missing row.
func ReleaseHoldTx(ctx context.Context, tx pgx.Tx, token string) error {
	if token == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `DELETE FROM seat_holds WHERE holder_hash = $1`, seatHash(token))
	return err
}

// SeatAvailability returns the seats actively held and the seats confirmed
// or promoted, as labels only: no holder information is ever returned.
func (s *Store) SeatAvailability(ctx context.Context, eventID int64) (held, taken []string, err error) {
	rows, err := s.pool.Query(ctx, `
		SELECT seat FROM seat_holds
		WHERE event_id = $1 AND expires_at > now()
		ORDER BY seat`, eventID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var seat string
		if err := rows.Scan(&seat); err != nil {
			return nil, nil, err
		}
		held = append(held, seat)
	}
	rows, err = s.pool.Query(ctx, `
		SELECT seat FROM registrations
		WHERE event_id = $1 AND seat IS NOT NULL
		  AND status IN ('confirmed', 'promoted')
		ORDER BY seat`, eventID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var seat string
		if err := rows.Scan(&seat); err != nil {
			return nil, nil, err
		}
		taken = append(taken, seat)
	}
	return held, taken, rows.Err()
}
