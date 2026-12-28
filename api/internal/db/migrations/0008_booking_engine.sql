-- +goose Up
-- The rules an event is booked under. They are copied from a template when the
-- event is created, so changing a template never changes a running event. The
-- default is how every event behaved before templates existed.
ALTER TABLE events
    ADD COLUMN template          TEXT NOT NULL DEFAULT 'custom',
    ADD COLUMN rules             JSONB NOT NULL DEFAULT
        '{"seat_choice":"pick","conflict":"event_line","max_per_person":1,"hold_minutes":0,"voucher":"off","window":"optional"}',
    ADD COLUMN series            TEXT NOT NULL DEFAULT '',
    ADD COLUMN venue             TEXT NOT NULL DEFAULT '',
    ADD COLUMN price_minor       BIGINT NOT NULL DEFAULT 0 CHECK (price_minor >= 0),
    ADD COLUMN currency          TEXT NOT NULL DEFAULT 'VND' CHECK (currency ~ '^[A-Z]{3}$'),
    ADD COLUMN booking_opens_at  TIMESTAMPTZ,
    ADD COLUMN booking_closes_at TIMESTAMPTZ;

UPDATE events SET rules = jsonb_set(rules, '{seat_choice}', '""') WHERE kind = 'general';

-- Templates saved by organizers. The built-in ones live in the code.
CREATE TABLE event_templates (
    key        TEXT PRIMARY KEY,
    spec       JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE registrations
    ADD COLUMN wanted_seat    TEXT,
    ADD COLUMN answers        JSONB NOT NULL DEFAULT '{}',
    ADD COLUMN price_minor    BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN discount_minor BIGINT NOT NULL DEFAULT 0;

-- How many places one email may hold is now a rule of the event, counted under
-- the event row lock, so the one-per-email index becomes a plain lookup index.
DROP INDEX registrations_active_email;
CREATE INDEX registrations_active_email
    ON registrations (event_id, lower(email))
    WHERE status IN ('confirmed', 'waitlisted', 'promoted');

CREATE TABLE vouchers (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code           TEXT NOT NULL,
    label          TEXT NOT NULL DEFAULT '',
    kind           TEXT NOT NULL CHECK (kind IN ('percent', 'amount')),
    value          BIGINT NOT NULL CHECK (value >= 0 AND (kind <> 'percent' OR value <= 100)),
    currency       TEXT NOT NULL DEFAULT '',
    max_uses       INTEGER CHECK (max_uses > 0),
    max_per_person INTEGER NOT NULL DEFAULT 1 CHECK (max_per_person > 0),
    valid_from     TIMESTAMPTZ,
    valid_until    TIMESTAMPTZ,
    active         BOOLEAN NOT NULL DEFAULT true,
    all_events     BOOLEAN NOT NULL DEFAULT false,
    series         TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX vouchers_code ON vouchers (lower(code));

CREATE TABLE voucher_events (
    voucher_id BIGINT NOT NULL REFERENCES vouchers(id) ON DELETE CASCADE,
    event_id   BIGINT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    PRIMARY KEY (voucher_id, event_id)
);

-- One row per booking that used a voucher. released_at is set when the booking
-- is cancelled, which gives the use back.
CREATE TABLE voucher_redemptions (
    registration_id BIGINT PRIMARY KEY REFERENCES registrations(id) ON DELETE CASCADE,
    voucher_id      BIGINT NOT NULL REFERENCES vouchers(id),
    redeemed_at     TIMESTAMPTZ NOT NULL,
    released_at     TIMESTAMPTZ
);
CREATE INDEX voucher_redemptions_voucher ON voucher_redemptions (voucher_id) WHERE released_at IS NULL;

-- +goose Down
-- Recreating the unique index fails if someone holds more than one place in
-- an event: cancel the extra bookings first.
DROP TABLE voucher_redemptions;
DROP TABLE voucher_events;
DROP TABLE vouchers;
DROP INDEX registrations_active_email;
CREATE UNIQUE INDEX registrations_active_email
    ON registrations (event_id, lower(email))
    WHERE status IN ('confirmed', 'waitlisted', 'promoted');
ALTER TABLE registrations
    DROP COLUMN discount_minor,
    DROP COLUMN price_minor,
    DROP COLUMN answers,
    DROP COLUMN wanted_seat;
DROP TABLE event_templates;
ALTER TABLE events
    DROP COLUMN booking_closes_at,
    DROP COLUMN booking_opens_at,
    DROP COLUMN currency,
    DROP COLUMN price_minor,
    DROP COLUMN venue,
    DROP COLUMN series,
    DROP COLUMN rules,
    DROP COLUMN template;
