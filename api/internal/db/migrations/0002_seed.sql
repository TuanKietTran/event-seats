-- +goose Up
INSERT INTO events (id, title, starts_at, capacity) VALUES
    (1, 'Launch party', now() + interval '7 days', 5),
    (2, 'Retro night', now() - interval '30 days', 3)
ON CONFLICT (id) DO NOTHING;

-- +goose Down
DELETE FROM events WHERE id IN (1, 2);
