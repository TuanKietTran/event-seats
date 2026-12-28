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
const eventColumns = `id, title, starts_at, capacity, created_at, kind, seats_per_row, row_labels, aisle_after,
	flow_steps, template, rules, series, venue, price_minor, currency, booking_opens_at, booking_closes_at, look`

// eventFields are the scan targets for eventColumns.
func eventFields(ev *Event) []any {
	return []any{
		&ev.ID, &ev.Title, &ev.StartsAt, &ev.Capacity, &ev.CreatedAt,
		&ev.Kind, &ev.SeatsPerRow, &ev.RowLabels, &ev.AisleAfter,
		(*flowStepsRaw)(&ev.FlowSteps), &ev.Template, &ev.Rules, &ev.Series, &ev.Venue,
		&ev.PriceMinor, &ev.Currency, &ev.BookingOpensAt, &ev.BookingClosesAt, &ev.Look,
	}
}

// DefaultCurrency is used when an event names none.
const DefaultCurrency = "VND"

// ListEvents returns all events with live confirmed and waitlisted counts.
func (s *Store) ListEvents(ctx context.Context) ([]EventSummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+eventColumns+`, c.confirmed, c.waitlisted
		FROM events
		CROSS JOIN LATERAL (
			SELECT COUNT(*) FILTER (WHERE status = 'confirmed') AS confirmed,
			       COUNT(*) FILTER (WHERE status = 'waitlisted') AS waitlisted
			FROM registrations
			WHERE event_id = events.id AND status IN ('confirmed', 'waitlisted', 'promoted')
		) c
		WHERE $1 = 0 OR tenant_id = $1
		ORDER BY starts_at ASC, id ASC`, s.tenant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := s.nowFn()
	events := make([]EventSummary, 0)
	for rows.Next() {
		var es EventSummary
		if err := rows.Scan(append(eventFields(&es.Event), &es.ConfirmedCount, &es.WaitlistedCount)...); err != nil {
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
	tenant, err := s.owner()
	if err != nil {
		return EventSummary{}, err
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return EventSummary{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}
	if startsAt.IsZero() {
		return EventSummary{}, fmt.Errorf("%w: starts_at is required", ErrInvalidInput)
	}
	tmpl, err := s.template(ctx, opts.Template)
	if err != nil {
		return EventSummary{}, err
	}
	if capacity == 0 && opts.Template != "" {
		capacity = tmpl.Capacity
	}
	if capacity <= 0 {
		return EventSummary{}, fmt.Errorf("%w: capacity must be greater than zero", ErrInvalidInput)
	}

	// Anything not sent comes from the template. Its layout only makes sense
	// for the same kind of event.
	if opts.Kind == "" {
		opts.Kind = tmpl.Kind
	}
	if opts.Kind == KindSeated && opts.SeatsPerRow == nil && opts.RowLabels == nil && opts.AisleAfter == nil {
		opts.SeatsPerRow, opts.RowLabels, opts.AisleAfter = tmpl.SeatsPerRow, tmpl.RowLabels, tmpl.AisleAfter
	}
	seating, err := resolveLayout(opts.Kind, opts.SeatsPerRow, opts.RowLabels, opts.AisleAfter)
	if err != nil {
		return EventSummary{}, err
	}

	ev := Event{
		Title: title, StartsAt: startsAt.UTC(), Capacity: capacity,
		Kind: seating.kind, SeatsPerRow: seating.seatsPerRow, RowLabels: seating.rowLabels, AisleAfter: seating.aisleAfter,
		FlowSteps: opts.FlowSteps, Template: tmpl.Key, Rules: tmpl.Rules,
		Series: opts.Series, Venue: opts.Venue, PriceMinor: opts.PriceMinor, Currency: opts.Currency,
		BookingOpensAt: opts.BookingOpensAt, BookingClosesAt: opts.BookingClosesAt,
	}
	if opts.Rules != nil {
		ev.Rules = *opts.Rules
	}
	if ev.Look = opts.Look; ev.Look == "" {
		ev.Look = tmpl.Look
	}
	if err := s.checkLook(ctx, s.pool, ev.Look); err != nil {
		return EventSummary{}, err
	}
	if opts.FlowSteps == nil {
		ev.FlowSteps = tmpl.FlowSteps
	}
	if ev.Currency == "" {
		ev.Currency = DefaultCurrency
	}
	if err := ev.normalize(); err != nil {
		return EventSummary{}, err
	}

	err = s.pool.QueryRow(ctx, `
		INSERT INTO events (title, starts_at, capacity, kind, seats_per_row, row_labels, aisle_after,
		                    flow_steps, template, rules, series, venue, price_minor, currency,
		                    booking_opens_at, booking_closes_at, tenant_id, look)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		RETURNING `+eventColumns,
		ev.Title, ev.StartsAt, ev.Capacity, ev.Kind, ev.SeatsPerRow, ev.RowLabels, ev.AisleAfter,
		flowStepsParam(ev.FlowSteps), ev.Template, ev.Rules, ev.Series, ev.Venue, ev.PriceMinor, ev.Currency,
		ev.BookingOpensAt, ev.BookingClosesAt, tenant, ev.Look,
	).Scan(eventFields(&ev)...)
	if err != nil {
		return EventSummary{}, err
	}

	return EventSummary{
		Event:  ev,
		IsPast: ev.StartsAt.Before(s.nowFn()),
	}, nil
}

// normalize validates the parts of an event that create and update share.
func (ev *Event) normalize() error {
	var err error
	if ev.FlowSteps, err = ValidateFlowSteps(ev.FlowSteps); err != nil {
		return err
	}
	if ev.Rules, err = validateRules(ev.Rules, ev.Kind); err != nil {
		return err
	}
	ev.Series, ev.Venue = strings.TrimSpace(ev.Series), strings.TrimSpace(ev.Venue)
	if len(ev.Series) > 120 || len(ev.Venue) > 120 {
		return fmt.Errorf("%w: series and venue are at most 120 characters", ErrInvalidInput)
	}
	if ev.PriceMinor < 0 {
		return fmt.Errorf("%w: price_minor cannot be negative", ErrInvalidInput)
	}
	if !currencyRe.MatchString(ev.Currency) {
		return fmt.Errorf("%w: currency must be three capital letters", ErrInvalidInput)
	}
	return validateWindow(ev.Rules, ev.BookingOpensAt, ev.BookingClosesAt, ev.StartsAt)
}

// EventDetail returns an event summary together with its registrations.
func (s *Store) EventDetail(ctx context.Context, id int64) (EventSummary, []Registration, error) {
	ev, err := s.FetchEvent(ctx, id)
	if err != nil {
		return EventSummary{}, nil, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT `+registrationColumns+`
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
	positions := map[string]int{}
	for rows.Next() {
		r, err := scanRegistration(rows)
		if err != nil {
			return EventSummary{}, nil, err
		}
		switch r.Status {
		case Confirmed:
			confirmed++
		case Waitlisted:
			waitlisted++
			lineKey := ""
			if ev.Rules.Conflict == ConflictSeatLine && r.WantedSeat != nil {
				lineKey = *r.WantedSeat
			}
			positions[lineKey]++
			pos := positions[lineKey]
			r.WaitlistPosition = &pos
		}
		regs = append(regs, *r)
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

// HasEvent reports whether the tenant has an event with exactly this title.
func (s *Store) HasEvent(ctx context.Context, title string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM events WHERE title = $1 AND `+ownEvent+`)`, title, s.tenant).Scan(&ok)
	return ok, err
}

// ownEvent limits an event query to the store's tenant, passed as $2.
const ownEvent = `($2 = 0 OR tenant_id = $2)`

// FetchEvent returns an event without locking it.
func (s *Store) FetchEvent(ctx context.Context, id int64) (Event, error) {
	return scanEvent(s.pool.QueryRow(ctx, `SELECT `+eventColumns+` FROM events WHERE id = $1 AND `+ownEvent, id, s.tenant))
}

// lockEvent returns the event row, locked for the rest of tx. Every booking
// decision takes this lock first. NO KEY keeps it from blocking inserts that
// only reference the event.
func (s *Store) lockEvent(ctx context.Context, tx pgx.Tx, id int64) (Event, error) {
	return scanEvent(tx.QueryRow(ctx, `SELECT `+eventColumns+` FROM events WHERE id = $1 AND `+ownEvent+` FOR NO KEY UPDATE`, id, s.tenant))
}

func scanEvent(row pgx.Row) (Event, error) {
	var ev Event
	err := row.Scan(eventFields(&ev)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, ErrEventNotFound
	}
	return ev, err
}
