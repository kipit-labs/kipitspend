-- +goose NO TRANSACTION
-- +goose Up
-- Spaces: money belongs to a space, not a person. This step makes each person's personal space and moves their
-- categories, entries, budgets and recurring templates to it; payment methods, import mappings and the rates used stay
-- the person's. A personal space's id is its person's id, and so is its one member's: the groups' entries, which still
-- write to a person's own entries, need no change until groups become spaces.
--
-- SQLite can't drop a column a foreign key uses: the four tables are rebuilt, with the foreign keys off so that
-- dropping the old ones cascades nothing (a pragma a transaction can't change, hence NO TRANSACTION).
PRAGMA foreign_keys = OFF;

BEGIN;

CREATE TABLE spaces (
    id         TEXT PRIMARY KEY,
    kind       TEXT NOT NULL CHECK (kind IN ('personal', 'couple', 'flat', 'trip', 'other')),
    -- '' for a personal space: the app names it in the person's language.
    name       TEXT NOT NULL DEFAULT '',
    -- What totals are in; changes only while the space has no entry.
    currency   TEXT NOT NULL DEFAULT 'EUR',
    created_at TEXT NOT NULL
) STRICT;

-- A member is a person of this instance (user_id) with a role, or, later, a guest by name.
CREATE TABLE space_members (
    id         TEXT PRIMARY KEY,
    space_id   TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    user_id    TEXT REFERENCES users (id) ON DELETE SET NULL,
    name       TEXT NOT NULL DEFAULT '',
    role       TEXT CHECK (role IN ('owner', 'editor', 'viewer')),
    weight     INTEGER NOT NULL DEFAULT 1 CHECK (weight BETWEEN 1 AND 100),
    position   INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
) STRICT;

CREATE UNIQUE INDEX space_members_user ON space_members (space_id, user_id) WHERE user_id IS NOT NULL;
CREATE INDEX space_members_of ON space_members (user_id);

INSERT INTO spaces (id, kind, currency, created_at) SELECT id, 'personal', home_currency, created_at FROM users;
INSERT INTO space_members (id, space_id, user_id, role, created_at) SELECT id, id, id, 'owner', created_at FROM users;

-- Every account has its personal space, however it is made (sign-up, a provider's sync, a passkey); it goes with them.
-- +goose StatementBegin
CREATE TRIGGER users_personal_space AFTER INSERT ON users BEGIN
    INSERT INTO spaces (id, kind, created_at) VALUES (NEW.id, 'personal', NEW.created_at);
    INSERT INTO space_members (id, space_id, user_id, role, created_at) VALUES (NEW.id, NEW.id, NEW.id, 'owner', NEW.created_at);
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER users_delete_personal_space BEFORE DELETE ON users BEGIN
    DELETE FROM spaces WHERE id = OLD.id AND kind = 'personal';
END;
-- +goose StatementEnd

ALTER TABLE users DROP COLUMN home_currency;

CREATE TABLE categories_new (
    id       TEXT PRIMARY KEY,
    space_id TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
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
INSERT INTO categories_new SELECT id, owner_id, kind, name, name_key, icon, colour, position, archived, is_other FROM categories;
DROP TABLE categories;
ALTER TABLE categories_new RENAME TO categories;
CREATE UNIQUE INDEX categories_name ON categories (space_id, kind, name_key);

CREATE TABLE recurring_new (
    id          TEXT PRIMARY KEY,
    space_id    TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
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
    created_at  TEXT NOT NULL,
    method_id   TEXT REFERENCES payment_methods (id) ON DELETE SET NULL,
    -- Whose today its entries are made by; NULL once they're gone: UTC.
    created_by  TEXT REFERENCES users (id) ON DELETE SET NULL
) STRICT;
INSERT INTO recurring_new SELECT id, owner_id, kind, amount, currency, rate, category_id, note, every, unit, anchor_day,
    next_date, paused, created_at, method_id, owner_id FROM recurring;
DROP TABLE recurring;
ALTER TABLE recurring_new RENAME TO recurring;
CREATE INDEX recurring_due ON recurring (next_date) WHERE paused = 0;
CREATE INDEX recurring_space ON recurring (space_id);

CREATE TABLE entries_new (
    id           TEXT PRIMARY KEY,
    space_id     TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    kind         TEXT NOT NULL CHECK (kind IN ('expense', 'income')),
    date         TEXT NOT NULL,
    amount       INTEGER NOT NULL CHECK (amount > 0),
    currency     TEXT NOT NULL,
    -- As typed, NULL in the space's currency.
    rate         TEXT,
    home_amount  INTEGER NOT NULL,
    category_id  TEXT NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    note         TEXT NOT NULL DEFAULT '',
    -- The note lowercased, spaces collapsed: search, and duplicates on import.
    note_key     TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    -- Deleting a template keeps the entries it made.
    recurring_id TEXT REFERENCES recurring (id) ON DELETE SET NULL,
    method_id    TEXT REFERENCES payment_methods (id) ON DELETE SET NULL,
    -- A person's own entry for what they put in a group (or got back from it), written by the group.
    pot_entry_id TEXT REFERENCES pot_entries (id) ON DELETE CASCADE
) STRICT;
INSERT INTO entries_new SELECT id, owner_id, kind, date, amount, currency, rate, home_amount, category_id, note, note_key,
    created_at, updated_at, recurring_id, method_id, pot_entry_id FROM entries;
DROP TABLE entries;
ALTER TABLE entries_new RENAME TO entries;
CREATE INDEX entries_space_date ON entries (space_id, date, id);
CREATE INDEX entries_category ON entries (category_id);
-- A date made twice (two runs at once, a crash between) is made once.
CREATE UNIQUE INDEX entries_recurring_date ON entries (recurring_id, date) WHERE recurring_id IS NOT NULL;
CREATE INDEX entries_pot_entry ON entries (pot_entry_id);

CREATE TABLE budgets_new (
    space_id    TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    category_id TEXT REFERENCES categories (id) ON DELETE CASCADE,
    month_limit INTEGER NOT NULL CHECK (month_limit > 0)
) STRICT;
INSERT INTO budgets_new SELECT owner_id, category_id, month_limit FROM budgets;
DROP TABLE budgets;
ALTER TABLE budgets_new RENAME TO budgets;
-- One per category, one overall: NULLs are distinct to a plain unique index.
CREATE UNIQUE INDEX budgets_space_category ON budgets (space_id, ifnull(category_id, ''));

COMMIT;

PRAGMA foreign_keys = ON;

-- +goose Down
-- The way back is the snapshot taken before migrating (<db>.pre-migrate-11): spaces can't be folded back into owners.
-- Fails on purpose, its message the way: "no such table: restore_the_pre_migrate_snapshot".
SELECT 1 FROM restore_the_pre_migrate_snapshot;
