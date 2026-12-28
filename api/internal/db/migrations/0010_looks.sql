-- +goose Up
-- A look is how a site presents its events: theme, page layout and the smaller
-- parts. The built-in looks live in the code, like the event templates.
CREATE TABLE looks (
    tenant_id  BIGINT NOT NULL REFERENCES tenants(id),
    key        TEXT NOT NULL,
    spec       JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, key)
);
-- Empty: never chosen, which shows the standard look.
ALTER TABLE tenants ADD COLUMN look TEXT NOT NULL DEFAULT '';
-- Empty: the event looks like the rest of the site.
ALTER TABLE events ADD COLUMN look TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE events DROP COLUMN look;
ALTER TABLE tenants DROP COLUMN look;
DROP TABLE looks;
