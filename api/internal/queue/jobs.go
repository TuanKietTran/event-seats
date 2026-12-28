package queue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/riverqueue/river"

	"github.com/TuanKietTran/event-seats/api/internal/mail"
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
	store Store
	mail  mail.Sender
}

// Work sends the signup confirmation email when mail is enabled and keeps
// the log line as the fallback when it is not. Send failures are returned
// so River retries; the seat stays taken either way.
func (w *notifyWorker) Work(ctx context.Context, job *river.Job[NotifyJobArgs]) error {
	logFallback := func() {
		slog.Info("registration.notify: simulated notification sent",
			"registration_id", job.Args.RegistrationID,
			"event_id", job.Args.EventID,
			"name", job.Args.Name,
			"email", job.Args.Email)
	}
	if w.mail == nil || w.store == nil {
		logFallback()
		return nil
	}
	reg, err := w.store.Registration(ctx, job.Args.RegistrationID)
	if errors.Is(err, registration.ErrRegistrationNotFound) {
		logFallback()
		return nil
	}
	if err != nil {
		return err
	}
	ev, err := w.store.FetchEvent(ctx, job.Args.EventID)
	if errors.Is(err, registration.ErrEventNotFound) {
		logFallback()
		return nil
	}
	if err != nil {
		return err
	}
	var status string
	switch reg.Status {
	case registration.Confirmed, registration.Promoted:
		status = "confirmed"
	case registration.Waitlisted:
		status = "waitlisted"
	default:
		logFallback()
		return nil
	}
	subject := fmt.Sprintf("Your registration for %s", ev.Title)
	if reg.Seat != nil {
		status += ", seat " + *reg.Seat + ","
	}
	text := fmt.Sprintf("Hello %s,\n\nYou are %s for %s.\n\nTo cancel, use \"Cancel my seat\" on the site and we will email you a one-time cancel link.\n", reg.Name, status, ev.Title)
	if err := w.mail.Send(ctx, reg.Email, subject, text); err != nil {
		if errors.Is(err, mail.ErrDisabled) {
			logFallback()
			return nil
		}
		return err
	}
	slog.Info("registration.notify: confirmation email sent",
		"registration_id", job.Args.RegistrationID,
		"event_id", job.Args.EventID,
		"status", status)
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
