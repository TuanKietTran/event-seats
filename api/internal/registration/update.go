package registration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// UpdateEvent applies a partial update to an event in one transaction. The
// event row is locked first, matching the order Signup and Cancel use, so a
// concurrent signup, cancel or second update cannot interleave. When capacity
// grew, the waitlisted people are promoted into the added seats inside this
// same transaction, one per added seat, and their registration.promoted jobs
// go into the outbox of the same transaction.
func (s *Store) UpdateEvent(ctx context.Context, eventID int64, patch EventPatch) (EventSummary, error) {
	if patch.Empty() {
		return EventSummary{}, fmt.Errorf("%w: send at least one field to update", ErrInvalidInput)
	}

	// A field that is not sent stays nil all the way to the UPDATE, so the
	// database keeps the value it already has instead of being written with a
	// zero.
	var (
		patchTitle    *string
		patchStartsAt *time.Time
		patchCapacity *int
	)
	if patch.Title != nil {
		title := strings.TrimSpace(*patch.Title)
		if title == "" {
			return EventSummary{}, fmt.Errorf("%w: title cannot be empty", ErrInvalidInput)
		}
		patchTitle = &title
	}
	if patch.StartsAt != nil {
		if patch.StartsAt.IsZero() {
			return EventSummary{}, fmt.Errorf("%w: starts_at is required", ErrInvalidInput)
		}
		startsAt := patch.StartsAt.UTC()
		patchStartsAt = &startsAt
	}
	if patch.Capacity != nil {
		if *patch.Capacity <= 0 {
			return EventSummary{}, fmt.Errorf("%w: capacity must be greater than zero", ErrInvalidInput)
		}
		capacity := *patch.Capacity
		patchCapacity = &capacity
	}
	var patchFlowSteps []byte
	if patch.FlowSteps != nil {
		flowSteps, err := ValidateFlowSteps(*patch.FlowSteps)
		if err != nil {
			return EventSummary{}, err
		}
		if len(flowSteps) == 0 {
			patchFlowSteps = []byte("[]")
		} else {
			data, err := json.Marshal(flowSteps)
			if err != nil {
				return EventSummary{}, fmt.Errorf("%w: flow_steps: %v", ErrInvalidInput, err)
			}
			patchFlowSteps = data
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return EventSummary{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ev, err := LockEvent(ctx, tx, eventID)
	if err != nil {
		return EventSummary{}, err
	}
	if ev.StartsAt.Before(s.nowFn()) {
		return EventSummary{}, fmt.Errorf("%w: %s", ErrPastEvent, ev.Title)
	}

	confirmed, err := countStatusTx(ctx, tx, eventID, Confirmed)
	if err != nil {
		return EventSummary{}, err
	}
	if patchCapacity != nil && *patchCapacity < confirmed {
		return EventSummary{}, fmt.Errorf("%w: %d seats are already confirmed", ErrCapacityBelowConfirmed, confirmed)
	}

	// Fields the patch does not send keep the value the event already has.
	seatsPerRow, rowLabels, aisleAfter := ev.SeatsPerRow, ev.RowLabels, ev.AisleAfter
	if patch.SeatsPerRow != nil {
		seatsPerRow = patch.SeatsPerRow
	}
	if patch.RowLabels != nil {
		rowLabels = patch.RowLabels
	}
	if patch.AisleAfter != nil {
		aisleAfter = patch.AisleAfter
	}
	seating, err := resolveLayout(ev.Kind, seatsPerRow, rowLabels, aisleAfter)
	if err != nil {
		return EventSummary{}, err
	}

	updated, err := applyEventPatchTx(ctx, tx, ev.ID, patchTitle, patchStartsAt, patchCapacity, seating, patchFlowSteps)
	if err != nil {
		return EventSummary{}, err
	}

	promoted := 0
	if patch.Capacity != nil {
		// One promotion per added seat, never more than the seats that are free.
		if free := updated.Capacity - confirmed; free > 0 {
			promoted, err = s.promoteWaitlistedTx(ctx, tx, eventID, updated.Capacity, free)
			if err != nil {
				return EventSummary{}, err
			}
		}
	}

	waitlisted, err := countStatusTx(ctx, tx, eventID, Waitlisted)
	if err != nil {
		return EventSummary{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return EventSummary{}, err
	}
	return EventSummary{
		Event:           updated,
		ConfirmedCount:  confirmed + promoted,
		WaitlistedCount: waitlisted,
		IsPast:          updated.StartsAt.Before(s.nowFn()),
	}, nil
}

// applyEventPatchTx writes the changes and returns the event as it is now. A
// nil argument leaves that column alone.
func applyEventPatchTx(ctx context.Context, tx pgx.Tx, id int64, patchTitle *string, patchStartsAt *time.Time, patchCapacity *int, seating layout, patchFlowSteps []byte) (Event, error) {
	var ev Event
	err := tx.QueryRow(ctx, `
		UPDATE events
		SET title = COALESCE($2, title),
		    starts_at = COALESCE($3, starts_at),
		    capacity = COALESCE($4, capacity),
		    kind = $5,
		    seats_per_row = $6,
		    row_labels = $7,
		    aisle_after = $8,
		    flow_steps = COALESCE($9, flow_steps)
		WHERE id = $1
		RETURNING `+eventColumns,
		id, patchTitle, patchStartsAt, patchCapacity, seating.kind, seating.seatsPerRow, seating.rowLabels, seating.aisleAfter, patchFlowSteps,
	).Scan(&ev.ID, &ev.Title, &ev.StartsAt, &ev.Capacity, &ev.CreatedAt,
		&ev.Kind, &ev.SeatsPerRow, &ev.RowLabels, &ev.AisleAfter, (*flowStepsRaw)(&ev.FlowSteps))
	if err != nil {
		return Event{}, err
	}
	return ev, nil
}

// promoteWaitlistedTx moves up to seats people from the waitlist into free
// seats, first in first out, and enqueues one registration.promoted job for
// each. It returns how many people were promoted.
func (s *Store) promoteWaitlistedTx(ctx context.Context, tx pgx.Tx, eventID int64, capacity, seats int) (int, error) {
	promoted := 0
	for i := 0; i < seats; i++ {
		reg, err := takeFirstWaitlistedTx(ctx, tx, eventID)
		if err != nil {
			if errors.Is(err, ErrNoWaitlisted) {
				break // the waitlist ran out before the seats did
			}
			return promoted, err
		}
		applied, err := promoteRegistrationTx(ctx, tx, reg)
		if err != nil {
			return promoted, err
		}
		if !applied {
			continue // another worker took this person first
		}
		promoted++
		slog.Info("event capacity raised, promoting from the waitlist",
			"event_id", eventID, "registration_id", reg.ID, "capacity", capacity)
		if s.enqueue != nil {
			if err := s.enqueue(ctx, tx, PromotedJobArgs{
				RegistrationID: reg.ID,
				EventID:        eventID,
				Name:           reg.Name,
				Email:          reg.Email,
			}); err != nil {
				return promoted, err
			}
		}
	}
	return promoted, nil
}
