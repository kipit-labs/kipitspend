-- +goose Up
-- Recurring entries: templates, the entries they made, and the time zone their "today" is in.

-- An IANA zone; '' until the app first tells it: UTC meanwhile.
ALTER TABLE users ADD COLUMN time_zone TEXT NOT NULL DEFAULT '';

CREATE TABLE recurring (
    id          TEXT PRIMARY KEY,
    owner_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('expense', 'income')),
    amount      INTEGER NOT NULL CHECK (amount > 0),
    currency    TEXT NOT NULL,
    rate        TEXT,
    category_id TEXT NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    note        TEXT NOT NULL DEFAULT '',
    every       INTEGER NOT NULL CHECK (every > 0),
    unit        TEXT NOT NULL CHECK (unit IN ('day', 'week', 'month')),
    -- The day of the month a monthly template falls on: the 31st comes back after a short month.
    anchor_day  INTEGER NOT NULL CHECK (anchor_day BETWEEN 1 AND 31),
    next_date   TEXT NOT NULL,
    paused      INTEGER NOT NULL DEFAULT 0 CHECK (paused IN (0, 1)),
    created_at  TEXT NOT NULL
) STRICT;

CREATE INDEX recurring_due ON recurring (next_date) WHERE paused = 0;
CREATE INDEX recurring_owner ON recurring (owner_id);

-- Deleting a template keeps the entries it made.
ALTER TABLE entries ADD COLUMN recurring_id TEXT REFERENCES recurring (id) ON DELETE SET NULL;
-- A date made twice (two runs at once, a crash between) is made once.
CREATE UNIQUE INDEX entries_recurring_date ON entries (recurring_id, date) WHERE recurring_id IS NOT NULL;

-- +goose Down
DROP INDEX entries_recurring_date;
ALTER TABLE entries DROP COLUMN recurring_id;
DROP TABLE recurring;
ALTER TABLE users DROP COLUMN time_zone;
