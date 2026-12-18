-- +goose Up
-- Money: categories, entries and the last rate used per pair. Every row has an owner and goes with their account.

-- The currency totals are in; changes only while the person has no entry.
ALTER TABLE users ADD COLUMN home_currency TEXT NOT NULL DEFAULT 'EUR';

CREATE TABLE categories (
    id       TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind     TEXT NOT NULL CHECK (kind IN ('expense', 'income')),
    name     TEXT NOT NULL,
    -- The name lowercased in Go: SQLite's lower() knows ASCII only.
    name_key TEXT NOT NULL,
    icon     TEXT NOT NULL,
    colour   TEXT NOT NULL,
    position INTEGER NOT NULL,
    archived INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
    -- The kind's fallback: never archived.
    is_other INTEGER NOT NULL DEFAULT 0 CHECK (is_other IN (0, 1))
) STRICT;

CREATE UNIQUE INDEX categories_name ON categories (owner_id, kind, name_key);

CREATE TABLE entries (
    id          TEXT PRIMARY KEY,
    owner_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('expense', 'income')),
    date        TEXT NOT NULL,
    amount      INTEGER NOT NULL CHECK (amount > 0),
    currency    TEXT NOT NULL,
    -- As typed, NULL in the home currency.
    rate        TEXT,
    home_amount INTEGER NOT NULL,
    category_id TEXT NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    note        TEXT NOT NULL DEFAULT '',
    -- The note lowercased, spaces collapsed: search, and duplicates on import.
    note_key    TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
) STRICT;

CREATE INDEX entries_owner_date ON entries (owner_id, date, id);
CREATE INDEX entries_category ON entries (category_id);

CREATE TABLE rates_used (
    owner_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    from_currency TEXT NOT NULL,
    to_currency   TEXT NOT NULL,
    rate          TEXT NOT NULL,
    used_at       TEXT NOT NULL,
    PRIMARY KEY (owner_id, from_currency, to_currency)
) STRICT;

-- +goose Down
DROP TABLE rates_used;
DROP TABLE entries;
DROP TABLE categories;
ALTER TABLE users DROP COLUMN home_currency;
