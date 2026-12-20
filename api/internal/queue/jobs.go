package queue

import (
	"context"
	"log/slog"

	"github.com/riverqueue/river"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// The three job kinds, in saga order:
//
//	registration.notify       signup outbox; logs the seat reservation
//	seat.released             cancellation outbox; promotes the next person
//	registration.promoted     promotion outbox; logs the win
type (
	// NotifyJobArgs is the signup outbox entry.
	NotifyJobArgs = registration.NotifyJobArgs
	// SeatReleasedJobArgs is the cancellation outbox entry.
	SeatReleasedJobArgs = registration.SeatReleasedJobArgs
	// PromotedJobArgs is the promotion outbox entry.
	PromotedJobArgs = registration.PromotedJobArgs
)

type notifyWorker struct {
	river.WorkerDefaults[NotifyJobArgs]
}

func (w *notifyWorker) Work(_ context.Context, job *river.Job[NotifyJobArgs]) error {
	slog.Info("registration.notify: simulated notification sent",
		"registration_id", job.Args.RegistrationID,
		"event_id", job.Args.EventID,
		"name", job.Args.Name,
		"email", job.Args.Email)
	return nil
}

type seatReleasedWorker struct {
	river.WorkerDefaults[SeatReleasedJobArgs]
	store Store
}

func (w *seatReleasedWorker) Work(ctx context.Context, job *river.Job[SeatReleasedJobArgs]) error {
	promoted, err := w.store.PromoteNext(ctx, job.Args.EventID)
	if err != nil {
		return err
	}
	slog.Info("seat.released: processed",
		"registration_id", job.Args.RegistrationID,
		"event_id", job.Args.EventID,
		"promoted", promoted)
	return nil
}

type promotedWorker struct {
	river.WorkerDefaults[PromotedJobArgs]
}

func (w *promotedWorker) Work(_ context.Context, job *river.Job[PromotedJobArgs]) error {
	slog.Info("registration.promoted: seat awarded",
		"registration_id", job.Args.RegistrationID,
		"event_id", job.Args.EventID,
		"name", job.Args.Name,
		"email", job.Args.Email)
	return nil
}
