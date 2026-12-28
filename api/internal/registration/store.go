package registration

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrEventNotFound means the event id is unknown.
	ErrEventNotFound = errors.New("event not found")
	// ErrPastEvent means the event has already started.
	ErrPastEvent = errors.New("event is in the past")
	// ErrDuplicateEmail means the email already holds an active seat for the event.
	ErrDuplicateEmail = errors.New("duplicate email")
	// ErrPersonLimit means the email already has as many bookings as the
	// event allows per person.
	ErrPersonLimit = errors.New("booking limit per person reached")
	// ErrBookingNotOpen means the booking window has not started.
	ErrBookingNotOpen = errors.New("booking has not opened yet")
	// ErrBookingClosed means the booking window is over.
	ErrBookingClosed = errors.New("booking is closed")
	// ErrSeatsAssigned means an edit would rename or remove seats people have.
	ErrSeatsAssigned = errors.New("seats are already booked or held")
	// ErrTemplateNotFound means no saved template has that key.
	ErrTemplateNotFound = errors.New("template not found")
	// ErrRegistrationNotFound means the registration id is unknown.
	ErrRegistrationNotFound = errors.New("registration not found")
	// ErrInvalidInput means a required field is missing or malformed.
	ErrInvalidInput = errors.New("invalid input")
	// ErrInvalidTransition means the requested state change is not allowed.
	ErrInvalidTransition = errors.New("invalid status transition")
	// ErrNoWaitlisted means nobody is on the waitlist.
	ErrNoWaitlisted = errors.New("nobody waitlisted")
	// ErrCapacityBelowConfirmed means the new capacity would drop confirmed
	// people who already hold a seat.
	ErrCapacityBelowConfirmed = errors.New("capacity is below the confirmed count")
)

// Store performs seat operations against the database, for one tenant.
type Store struct {
	*core
	// tenant is whose data this store sees. Event lookups and locks filter by
	// it, so another tenant's event is simply not found.
	tenant int64
}

// core is what the stores of all tenants share.
type core struct {
	pool    *pgxpool.Pool
	now     func() time.Time
	enqueue EnqueueFunc
	holdTTL time.Duration
	doors   sync.Map // event id -> chan struct{}, see enter
}

// connsPerEvent is how many connections may wait for one event's row lock.
const connsPerEvent = 2

// enter waits for a turn at an event, before a connection is taken. Only one
// transaction at a time gets past the row lock anyway; without this, a rush on
// one event would fill the pool with waiting connections and nobody could even
// look at the other events.
func (c *core) enter(ctx context.Context, eventID int64) (leave func(), err error) {
	door, _ := c.doors.LoadOrStore(eventID, make(chan struct{}, connsPerEvent))
	turn := door.(chan struct{})
	select {
	case turn <- struct{}{}:
		return func() { <-turn }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// NewStore returns a Store for the main tenant, backed by pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{core: &core{pool: pool}, tenant: MainTenant}
}

// SetEnqueueFunc lets the queue layer inject transactional job inserts so
// the saga steps can enqueue their outbox entries.
func (s *Store) SetEnqueueFunc(fn EnqueueFunc) {
	s.enqueue = fn
}

// SetNowFunc overrides the clock used for past-event and cancellation timestamps.
func (s *Store) SetNowFunc(fn func() time.Time) {
	s.now = fn
}

// SetHoldTTL sets how long seat holds stay valid; zero means the default.
func (s *Store) SetHoldTTL(d time.Duration) {
	s.holdTTL = d
}

// Pool exposes the connection pool.
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

func (s *Store) nowFn() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now().UTC()
}
