-- +goose Up
-- Seat column on registrations: locked/persisted seat for seated events.
ALTER TABLE registrations ADD COLUMN seat TEXT;

-- First come first served: one confirmed/promoted seat per (event, seat).
CREATE UNIQUE INDEX uq_registrations_event_seat ON registrations (event_id, seat)
    WHERE seat IS NOT NULL AND status IN ('confirmed', 'promoted');

-- Configurable booking flow: JSON array of at most 4 step definitions.
ALTER TABLE events ADD COLUMN flow_steps JSONB NOT NULL DEFAULT '[]';
ALTER TABLE events ADD CONSTRAINT events_flow_steps_is_array
    CHECK (jsonb_typeof(flow_steps) = 'array' AND jsonb_array_length(flow_steps) <= 4);

-- Seat holds: short-lived reservation of a seat while a booker goes
-- through the intermediate flow steps. Only the sha256 of the token is
-- stored, never the token itself.
CREATE TABLE seat_holds (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id     INTEGER NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    seat         TEXT NOT NULL,
    holder_hash  BYTEA NOT NULL,
    selections   JSONB NOT NULL DEFAULT '{}',
    expires_at   TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uq_seat_holds_event_seat ON seat_holds (event_id, seat);
CREATE INDEX seat_holds_expires_at_idx ON seat_holds (expires_at);

-- Backfill seats for existing seated events' confirmed/promoted
-- registrations in (created_at, id) order, using the same labelling as
-- web/src/features/events/layout.ts: letters -> "A1", numbers -> "1-1".
WITH ordered AS (
    SELECT r.id, r.event_id,
           ROW_NUMBER() OVER (PARTITION BY r.event_id
                              ORDER BY r.created_at, r.id) AS pos
    FROM registrations r
    JOIN events e ON e.id = r.event_id
    WHERE e.kind = 'seated'
      AND r.status IN ('confirmed', 'promoted')
      AND r.seat IS NULL
)
UPDATE registrations r
SET seat = CASE
        -- row_labels = 'numbers': "1-1", "1-2", "2-1", ...
        WHEN e.row_labels = 'numbers'
        THEN (o.pos - 1) / COALESCE(e.seats_per_row, 8) + 1
             || '-' || ((o.pos - 1) % COALESCE(e.seats_per_row, 8) + 1)
        -- row_labels = 'letters': "A1", ..., "Z1", then "271", "272", ...
        WHEN (o.pos - 1) / COALESCE(e.seats_per_row, 8) < 26
        THEN chr(65 + (o.pos - 1) / COALESCE(e.seats_per_row, 8))
             || ((o.pos - 1) % COALESCE(e.seats_per_row, 8) + 1)::text
        ELSE ((o.pos - 1) / COALESCE(e.seats_per_row, 8) + 1)::text
             || ((o.pos - 1) % COALESCE(e.seats_per_row, 8) + 1)::text
    END
FROM ordered o
JOIN events e ON e.id = o.event_id
WHERE r.id = o.id;

-- +goose Down
DROP TABLE IF EXISTS seat_holds;
ALTER TABLE events DROP CONSTRAINT IF EXISTS events_flow_steps_is_array;
ALTER TABLE events DROP COLUMN IF EXISTS flow_steps;
DROP INDEX IF EXISTS uq_registrations_event_seat;
ALTER TABLE registrations DROP COLUMN IF EXISTS seat;