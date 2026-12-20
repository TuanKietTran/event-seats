-- +goose Up
ALTER TABLE events
    ADD COLUMN kind          TEXT NOT NULL DEFAULT 'seated',
    ADD COLUMN seats_per_row INTEGER,
    ADD COLUMN row_labels    TEXT,
    ADD COLUMN aisle_after   INTEGER;

ALTER TABLE events
    ADD CONSTRAINT events_kind_check CHECK (kind IN ('seated', 'general')),
    ADD CONSTRAINT events_row_labels_check CHECK (row_labels IN ('letters', 'numbers'));

-- Every row at this point is a seated event, so give it the seated defaults.
UPDATE events
SET seats_per_row = 8, row_labels = 'letters', aisle_after = 0
WHERE kind = 'seated';

-- A general event has no seat layout; a seated event needs a complete one.
ALTER TABLE events
    ADD CONSTRAINT events_kind_layout_check CHECK (
        (kind = 'general' AND seats_per_row IS NULL AND row_labels IS NULL AND aisle_after IS NULL)
        OR (kind = 'seated' AND seats_per_row IS NOT NULL AND seats_per_row BETWEEN 1 AND 20
            AND row_labels IS NOT NULL
            AND aisle_after IS NOT NULL AND aisle_after BETWEEN 0 AND seats_per_row - 1)
    );

-- +goose Down
ALTER TABLE events DROP CONSTRAINT events_kind_layout_check;
ALTER TABLE events DROP CONSTRAINT events_row_labels_check;
ALTER TABLE events DROP CONSTRAINT events_kind_check;
ALTER TABLE events DROP COLUMN aisle_after;
ALTER TABLE events DROP COLUMN row_labels;
ALTER TABLE events DROP COLUMN seats_per_row;
ALTER TABLE events DROP COLUMN kind;