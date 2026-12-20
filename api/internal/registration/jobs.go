package registration

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// JobArgs is the common shape of the three saga job kinds.
type JobArgs interface {
	Kind() string
}

// EnqueueFunc inserts a River job of any kind inside tx.
type EnqueueFunc func(ctx context.Context, tx pgx.Tx, args JobArgs) error

// The three job kinds, in saga order:
//
//	registration.notify       signup outbox; logs the seat reservation
//	seat.released             cancellation outbox; promotes the next person
//	registration.promoted     promotion outbox; logs the win
type (
	// NotifyJobArgs is the signup outbox entry. The worker simulates the
	// notification by logging. On failure River retries with backoff and then
	// discards the job; the seat stays taken either way.
	NotifyJobArgs struct {
		RegistrationID int64  `json:"registration_id"`
		EventID        int64  `json:"event_id"`
		Name           string `json:"name"`
		Email          string `json:"email"`
	}

	// SeatReleasedJobArgs is the cancellation outbox entry. Its worker
	// promotes the next person in line; transient errors are returned so
	// River retries the step until the promotion is applied.
	SeatReleasedJobArgs struct {
		RegistrationID int64 `json:"registration_id"`
		EventID        int64 `json:"event_id"`
	}

	// PromotedJobArgs is the promotion outbox entry. The worker logs the
	// win; on failure River retries and then dead-letters the job while the
	// confirmed seat stays given.
	PromotedJobArgs struct {
		RegistrationID int64  `json:"registration_id"`
		EventID        int64  `json:"event_id"`
		Name           string `json:"name"`
		Email          string `json:"email"`
	}
)

// Kind identifies the River job kind for signup notifications.
func (NotifyJobArgs) Kind() string { return "registration.notify" }

// Kind identifies the River job kind for released seats.
func (SeatReleasedJobArgs) Kind() string { return "seat.released" }

// Kind identifies the River job kind for waitlist promotions.
func (PromotedJobArgs) Kind() string { return "registration.promoted" }
