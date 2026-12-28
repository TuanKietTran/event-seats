package registration

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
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

// CreateSeatHold reserves a seat for the caller while they check out. The event
// row lock serializes holds, bookings and promotions, so two people can never
// win the same seat, and a seat somebody already waits for is not up for grabs.
// It returns the one-time hold token.
func (s *Store) CreateSeatHold(ctx context.Context, eventID int64, seat string) (*SeatHold, error) {
	seat = strings.TrimSpace(seat)
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	hold := &SeatHold{Seat: seat, HoldToken: hex.EncodeToString(tokenBytes)}

	err := s.withEvent(ctx, eventID, func(tx pgx.Tx, ev Event) error {
		now := s.nowFn()
		if err := ev.checkOpen(now); err != nil {
			return err
		}
		if ev.Rules.SeatChoice != SeatPick {
			return fmt.Errorf("%w: this event does not let people pick seats", ErrInvalidInput)
		}
		if _, err := seatIndex(seat, ev); err != nil {
			return err
		}
		if _, err := s.dropExpiredHoldsTx(ctx, tx, ev); err != nil {
			return err
		}
		a, err := available(ctx, tx, ev, now)
		if err != nil {
			return err
		}
		if a.places == 0 {
			return ErrNoSeats
		}
		l, err := waitingLine(ctx, tx, ev.ID)
		if err != nil {
			return err
		}
		if !a.free(seat) || l.ahead(ev, seat) {
			return ErrSeatTaken
		}

		ttl := s.effectiveHoldTTL()
		if ev.Rules.HoldMinutes > 0 {
			ttl = time.Duration(ev.Rules.HoldMinutes) * time.Minute
		}
		return tx.QueryRow(ctx, `
			INSERT INTO seat_holds (event_id, seat, holder_hash, expires_at)
			VALUES ($1, $2, $3, $4)
			RETURNING expires_at`,
			eventID, seat, seatHash(hold.HoldToken), now.Add(ttl)).Scan(&hold.ExpiresAt)
	})
	if err != nil {
		return nil, err
	}
	return hold, nil
}

// ReleaseSeatHold gives up the hold identified by the token, offers the seat to
// the waitlist and returns the seat. An unknown, already released or expired
// token is ErrHoldNotFound.
func (s *Store) ReleaseSeatHold(ctx context.Context, token string) (string, error) {
	var eventID int64
	err := s.pool.QueryRow(ctx, `SELECT event_id FROM seat_holds WHERE holder_hash = $1`, seatHash(token)).Scan(&eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrHoldNotFound
	}
	if err != nil {
		return "", err
	}
	var seat string
	err = s.withEvent(ctx, eventID, func(tx pgx.Tx, ev Event) error {
		var err error
		if seat, err = s.claimSeatHoldTx(ctx, tx, ev.ID, token); err != nil {
			return err
		}
		_, err = s.settleTx(ctx, tx, ev, 1)
		return err
	})
	return seat, err
}

// claimSeatHoldTx ends a live hold of the event and returns its seat, which is
// free for the rest of tx to book or hand on.
func (s *Store) claimSeatHoldTx(ctx context.Context, tx pgx.Tx, eventID int64, token string) (string, error) {
	var seat string
	err := tx.QueryRow(ctx, `
		DELETE FROM seat_holds
		WHERE holder_hash = $1 AND event_id = $2 AND expires_at > $3
		RETURNING seat`, seatHash(token), eventID, s.nowFn()).Scan(&seat)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrHoldNotFound
	}
	return seat, err
}

// SeatMap is who-less seat information: labels only, never a holder.
type SeatMap struct {
	Held  []string // reserved during someone's checkout
	Taken []string // booked
	// Waiting is how many people wait for a particular seat.
	Waiting map[string]int
}

// SeatAvailability returns the seat map of an event.
func (s *Store) SeatAvailability(ctx context.Context, eventID int64) (SeatMap, error) {
	m := SeatMap{Waiting: map[string]int{}}
	rows, err := s.pool.Query(ctx, `
		SELECT 'held', seat, 1 FROM seat_holds WHERE event_id = $1 AND expires_at > $2
		UNION ALL
		SELECT 'taken', seat, 1 FROM registrations
		WHERE event_id = $1 AND seat IS NOT NULL AND status IN ('confirmed', 'promoted')
		UNION ALL
		SELECT 'waiting', wanted_seat, count(*) FROM registrations
		WHERE event_id = $1 AND wanted_seat IS NOT NULL AND status = 'waitlisted'
		GROUP BY wanted_seat
		ORDER BY 1, 2`, eventID, s.nowFn())
	if err != nil {
		return m, err
	}
	var state, seat string
	var n int
	_, err = pgx.ForEachRow(rows, []any{&state, &seat, &n}, func() error {
		switch state {
		case "held":
			m.Held = append(m.Held, seat)
		case "taken":
			m.Taken = append(m.Taken, seat)
		default:
			m.Waiting[seat] = n
		}
		return nil
	})
	return m, err
}
