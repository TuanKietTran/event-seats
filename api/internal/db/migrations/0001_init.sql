-- +goose Up
CREATE TABLE events (
    id         BIGINT PRIMARY KEY,
    title      TEXT NOT NULL,
    starts_at  TIMESTAMPTZ NOT NULL,
    capacity   INTEGER NOT NULL CHECK (capacity > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE registrations (
    id           BIGINT PRIMARY KEY,
    event_id     BIGINT NOT NULL REFERENCES events(id),
    name         TEXT NOT NULL,
    email        TEXT NOT NULL,
    status       TEXT NOT NULL CHECK (status IN ('requested', 'confirmed', 'waitlisted', 'rejected', 'cancelled', 'promoted')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    cancelled_at TIMESTAMPTZ
);

-- One active (seat-taking) registration per email per event.
CREATE UNIQUE INDEX registrations_active_email
    ON registrations (event_id, lower(email))
    WHERE status IN ('confirmed', 'waitlisted', 'promoted');

-- Serves waitlist ranking by created_at.
CREATE INDEX registrations_waitlist
    ON registrations (event_id, created_at, id)
    WHERE status IN ('waitlisted', 'promoted');

-- +goose Down
DROP TABLE registrations;
DROP TABLE events;
