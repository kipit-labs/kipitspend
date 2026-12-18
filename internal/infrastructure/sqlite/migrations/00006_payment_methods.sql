-- +goose Up
-- Payment methods: how a person pays (a card, cash, an account), named by them. Archived rather than deleted, so the
-- entries that name one keep it.
CREATE TABLE payment_methods (
    id         TEXT PRIMARY KEY,
    owner_id   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    -- The name lowercased in Go: SQLite's lower() knows ASCII only.
    name_key   TEXT NOT NULL,
    position   INTEGER NOT NULL,
    archived   INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
    created_at TEXT NOT NULL
) STRICT;

CREATE UNIQUE INDEX payment_methods_name ON payment_methods (owner_id, name_key);

ALTER TABLE entries ADD COLUMN method_id TEXT REFERENCES payment_methods (id) ON DELETE SET NULL;
ALTER TABLE recurring ADD COLUMN method_id TEXT REFERENCES payment_methods (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE recurring DROP COLUMN method_id;
ALTER TABLE entries DROP COLUMN method_id;
DROP TABLE payment_methods;
