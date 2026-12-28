package registration

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// eventColumns lists the event columns every event read returns, in scan order.
const eventColumns = `id, title, starts_at, capacity, created_at, kind, seats_per_row, row_labels, aisle_after, flow_steps`

// ListEvents returns all events with live confirmed and waitlisted counts.
func (s *Store) ListEvents(ctx context.Context) ([]EventSummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT
			e.id, e.title, e.starts_at, e.capacity, e.created_at,
			e.kind, e.seats_per_row, e.row_labels, e.aisle_after,
			COUNT(*) FILTER (WHERE r.status = 'confirmed') AS confirmed_count,
			COUNT(*) FILTER (WHERE r.status = 'waitlisted') AS waitlisted_count
		FROM events e
		LEFT JOIN registrations r ON r.event_id = e.id
		GROUP BY e.id
		ORDER BY e.starts_at ASC, e.id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := s.nowFn()
	events := make([]EventSummary, 0)
	for rows.Next() {
		var es EventSummary
		if err := rows.Scan(
			&es.ID, &es.Title, &es.StartsAt, &es.Capacity, &es.CreatedAt,
			&es.Kind, &es.SeatsPerRow, &es.RowLabels, &es.AisleAfter,
			(*flowStepsRaw)(&es.FlowSteps),
			&es.ConfirmedCount, &es.WaitlistedCount,
		); err != nil {
			return nil, err
		}
		es.IsPast = es.StartsAt.Before(now)
		events = append(events, es)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return events, nil
}

// CreateEvent inserts a new event and returns its summary. opts carries the
// optional kind and seat layout fields.
func (s *Store) CreateEvent(ctx context.Context, title string, startsAt time.Time, capacity int, opts CreateOptions) (EventSummary, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return EventSummary{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}
	if startsAt.IsZero() {
		return EventSummary{}, fmt.Errorf("%w: starts_at is required", ErrInvalidInput)
	}
	if capacity <= 0 {
		return EventSummary{}, fmt.Errorf("%w: capacity must be greater than zero", ErrInvalidInput)
	}

	seating, err := resolveLayout(opts.Kind, opts.SeatsPerRow, opts.RowLabels, opts.AisleAfter)
	if err != nil {
		return EventSummary{}, err
	}

	flowSteps, err := ValidateFlowSteps(opts.FlowSteps)
	if err != nil {
		return EventSummary{}, err
	}

	var ev Event
	err = s.pool.QueryRow(ctx, `
		INSERT INTO events (title, starts_at, capacity, kind, seats_per_row, row_labels, aisle_after, flow_steps)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING `+eventColumns,
		title, startsAt.UTC(), capacity, seating.kind, seating.seatsPerRow, seating.rowLabels, seating.aisleAfter, flowStepsParam(flowSteps),
	).Scan(&ev.ID, &ev.Title, &ev.StartsAt, &ev.Capacity, &ev.CreatedAt,
		&ev.Kind, &ev.SeatsPerRow, &ev.RowLabels, &ev.AisleAfter, (*flowStepsRaw)(&ev.FlowSteps))
	if err != nil {
		return EventSummary{}, err
	}

	return EventSummary{
		Event:  ev,
		IsPast: ev.StartsAt.Before(s.nowFn()),
	}, nil
}

// EventDetail returns an event summary together with its registrations.
func (s *Store) EventDetail(ctx context.Context, id int64) (EventSummary, []Registration, error) {
	ev, err := fetchEvent(ctx, s.pool, id)
	if err != nil {
		return EventSummary{}, nil, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, event_id, name, email, status, created_at, cancelled_at
		FROM registrations
		WHERE event_id = $1
		ORDER BY created_at ASC, id ASC`, id)
	if err != nil {
		return EventSummary{}, nil, err
	}
	defer rows.Close()

	regs := make([]Registration, 0)
	confirmed := 0
	waitlisted := 0
	for rows.Next() {
		var r Registration
		if err := rows.Scan(
			&r.ID, &r.EventID, &r.Name, &r.Email, &r.Status, &r.CreatedAt, &r.CancelledAt,
		); err != nil {
			return EventSummary{}, nil, err
		}
		switch r.Status {
		case Confirmed:
			confirmed++
		case Waitlisted:
			waitlisted++
			pos := waitlisted
			r.WaitlistPosition = &pos
		}
		regs = append(regs, r)
	}
	if err := rows.Err(); err != nil {
		return EventSummary{}, nil, err
	}

	summary := EventSummary{
		Event:           ev,
		ConfirmedCount:  confirmed,
		WaitlistedCount: waitlisted,
		IsPast:          ev.StartsAt.Before(s.nowFn()),
	}
	return summary, regs, nil
}

// FetchEvent returns an event without locking it.
func (s *Store) FetchEvent(ctx context.Context, id int64) (Event, error) {
	return fetchEvent(ctx, s.pool, id)
}

// LockEvent returns the event row for update inside tx.
func LockEvent(ctx context.Context, tx pgx.Tx, id int64) (Event, error) {
	return fetchEventForUpdate(ctx, tx, id)
}

func fetchEvent(ctx context.Context, q pgxRunner, id int64) (Event, error) {
	var ev Event
	err := q.QueryRow(ctx, `
		SELECT `+eventColumns+`
		FROM events
		WHERE id = $1`, id).
		Scan(&ev.ID, &ev.Title, &ev.StartsAt, &ev.Capacity, &ev.CreatedAt,
			&ev.Kind, &ev.SeatsPerRow, &ev.RowLabels, &ev.AisleAfter, (*flowStepsRaw)(&ev.FlowSteps))
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, ErrEventNotFound
	}
	if err != nil {
		return Event{}, err
	}
	return ev, nil
}

func fetchEventForUpdate(ctx context.Context, tx pgx.Tx, id int64) (Event, error) {
	var ev Event
	err := tx.QueryRow(ctx, `
		SELECT `+eventColumns+`
		FROM events
		WHERE id = $1
		FOR UPDATE`, id).
		Scan(&ev.ID, &ev.Title, &ev.StartsAt, &ev.Capacity, &ev.CreatedAt,
			&ev.Kind, &ev.SeatsPerRow, &ev.RowLabels, &ev.AisleAfter, (*flowStepsRaw)(&ev.FlowSteps))
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, ErrEventNotFound
	}
	if err != nil {
		return Event{}, err
	}
	return ev, nil
}
