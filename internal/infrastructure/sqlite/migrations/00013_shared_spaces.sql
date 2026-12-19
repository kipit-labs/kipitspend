-- +goose NO TRANSACTION
-- +goose Up
-- Shared spaces: each group becomes a space, its members, categories, entries, shares, rules and links those of the
-- space, with the same ids. An expense lives once, in its space: the entries a group wrote to its members' own (and
-- the "Shared" categories they went in, when nothing else uses them) go. Every person member of a group becomes an
-- owner of the space: until now any member could do anything.
--
-- entries is rebuilt (new kinds, a category only for expenses and incomes, no pot_entry_id): foreign keys off, as in
-- 00012.
PRAGMA foreign_keys = OFF;

BEGIN;

ALTER TABLE spaces ADD COLUMN starts TEXT;
ALTER TABLE spaces ADD COLUMN ends TEXT;
-- A whole-trip limit in minor units of currency, 0 for none; the monthly budgets are apart.
ALTER TABLE spaces ADD COLUMN budget INTEGER NOT NULL DEFAULT 0 CHECK (budget >= 0);
-- Read month by month: any space but a trip, until its owners choose.
ALTER TABLE spaces ADD COLUMN monthly INTEGER NOT NULL DEFAULT 1 CHECK (monthly IN (0, 1));
ALTER TABLE spaces ADD COLUMN closed_at TEXT;

INSERT INTO spaces (id, kind, name, currency, created_at, starts, ends, budget, monthly, closed_at)
    SELECT id, kind, name, currency, created_at, starts, ends, budget, monthly, closed_at FROM pots;
INSERT INTO space_members (id, space_id, user_id, name, role, weight, position, created_at)
    SELECT id, pot_id, user_id, name, CASE WHEN user_id IS NULL THEN NULL ELSE 'owner' END, weight, position, created_at
    FROM pot_members;

-- shortcut: name_key is lower(name), ASCII only: an accented capital stays (É); rename the category to fix one.
INSERT INTO categories (id, space_id, kind, name, name_key, icon, colour, position, is_other)
    SELECT id, pot_id, 'expense', name, lower(name), icon, colour, position, lower(name) IN ('other', 'autre') FROM pot_categories;

-- A space's rules: what the members an expense is for owe, by brackets of its amount, instead of their weights.
CREATE TABLE space_rules (
    id         TEXT PRIMARY KEY,
    space_id   TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    -- JSON [{upTo, bp}]: limits in minor units going up, the last 0 (open); basis points.
    brackets   TEXT NOT NULL,
    is_default INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
    position   INTEGER NOT NULL,
    created_at TEXT NOT NULL
) STRICT;
INSERT INTO space_rules SELECT id, pot_id, name, brackets, is_default, position, created_at FROM pot_rules;
CREATE INDEX space_rules_space ON space_rules (space_id, position);

-- A space's share links: people without an account read it until it expires or goes. Only the token's SHA-256 is kept.
CREATE TABLE space_links (
    id         TEXT PRIMARY KEY,
    space_id   TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    token_hash BLOB NOT NULL UNIQUE,
    created_by TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
) STRICT;
INSERT INTO space_links SELECT id, pot_id, token_hash, created_by, created_at, expires_at FROM pot_links;
CREATE INDEX space_links_space ON space_links (space_id, expires_at);

CREATE TABLE entries_new (
    id           TEXT PRIMARY KEY,
    space_id     TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    -- put_in and transfer are a shared space's: money into its pot, and between members (or from the pot).
    kind         TEXT NOT NULL CHECK (kind IN ('expense', 'income', 'put_in', 'transfer')),
    date         TEXT NOT NULL,
    amount       INTEGER NOT NULL CHECK (amount > 0),
    currency     TEXT NOT NULL,
    -- As typed, NULL in the space's currency.
    rate         TEXT,
    home_amount  INTEGER NOT NULL,
    -- An expense's or an income's, none for the pot's moves.
    category_id  TEXT REFERENCES categories (id) ON DELETE CASCADE,
    note         TEXT NOT NULL DEFAULT '',
    -- The note lowercased, spaces collapsed: search, and duplicates on import.
    note_key     TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    -- Deleting a template keeps the entries it made.
    recurring_id TEXT REFERENCES recurring (id) ON DELETE SET NULL,
    method_id    TEXT REFERENCES payment_methods (id) ON DELETE SET NULL,
    -- A shared space's: who paid, put in, or paid a transfer (NULL: the pot), a transfer's receiver, and the rule an
    -- expense was shared by (NULL: by the members' weights). Members an entry names can't be removed.
    member_id    TEXT REFERENCES space_members (id),
    to_member_id TEXT REFERENCES space_members (id),
    rule_id      TEXT REFERENCES space_rules (id) ON DELETE SET NULL,
    created_by   TEXT REFERENCES users (id) ON DELETE SET NULL,
    CHECK ((kind IN ('expense', 'income')) = (category_id IS NOT NULL))
) STRICT;
INSERT INTO entries_new (id, space_id, kind, date, amount, currency, rate, home_amount, category_id, note, note_key,
        created_at, updated_at, recurring_id, method_id)
    SELECT id, space_id, kind, date, amount, currency, rate, home_amount, category_id, note, note_key, created_at,
        updated_at, recurring_id, method_id FROM entries WHERE pot_entry_id IS NULL;
-- A spent entry whose category went falls back to its space's Other one.
-- shortcut: note_key is lower(trim(note)), ASCII only and inner spaces kept; editing the entry sets it right.
INSERT INTO entries_new (id, space_id, kind, date, amount, currency, rate, home_amount, category_id, note, note_key,
        created_at, updated_at, member_id, to_member_id, rule_id, created_by)
    SELECT e.id, e.pot_id, CASE e.kind WHEN 'spent' THEN 'expense' ELSE e.kind END, e.date, e.amount, p.currency, NULL, e.amount,
        CASE WHEN e.kind = 'spent' THEN coalesce(e.category_id, (SELECT c.id FROM categories c WHERE c.space_id = e.pot_id
            AND c.kind = 'expense' ORDER BY c.is_other DESC, c.position LIMIT 1)) END,
        e.note, lower(trim(e.note)), e.created_at, e.updated_at, e.member_id, e.to_member_id, e.rule_id, e.created_by
    FROM pot_entries e JOIN pots p ON p.id = e.pot_id;
DROP TABLE entries;
ALTER TABLE entries_new RENAME TO entries;
CREATE INDEX entries_space_date ON entries (space_id, date, id);
CREATE INDEX entries_category ON entries (category_id);
-- A date made twice (two runs at once, a crash between) is made once.
CREATE UNIQUE INDEX entries_recurring_date ON entries (recurring_id, date) WHERE recurring_id IS NOT NULL;
CREATE INDEX entries_member ON entries (member_id);
CREATE INDEX entries_to_member ON entries (to_member_id);

-- Each member's part of an expense of a shared space, set on save: they add up to its amount.
CREATE TABLE entry_shares (
    entry_id  TEXT NOT NULL REFERENCES entries (id) ON DELETE CASCADE,
    member_id TEXT NOT NULL REFERENCES space_members (id),
    amount    INTEGER NOT NULL CHECK (amount >= 0),
    PRIMARY KEY (entry_id, member_id)
) STRICT;
INSERT INTO entry_shares SELECT pot_entry_id, member_id, amount FROM pot_shares;
CREATE INDEX entry_shares_member ON entry_shares (member_id);

-- The personal categories the groups' entries went in, now empty.
DELETE FROM categories WHERE kind = 'expense' AND space_id IN (SELECT id FROM spaces WHERE kind = 'personal')
    AND (id IN (SELECT category_id FROM pot_members) OR name_key IN ('shared', 'commun'))
    AND NOT EXISTS (SELECT 1 FROM entries WHERE category_id = categories.id)
    AND NOT EXISTS (SELECT 1 FROM recurring WHERE category_id = categories.id)
    AND NOT EXISTS (SELECT 1 FROM budgets WHERE category_id = categories.id);

DROP TRIGGER users_delete_pots;
DROP TABLE pot_shares;
DROP TABLE pot_entries;
DROP TABLE pot_rules;
DROP TABLE pot_links;
DROP TABLE pot_categories;
DROP TABLE pot_members;
DROP TABLE pots;

-- A deleted account stays a guest by their last name where they are a member; where they were the last owner, the
-- earliest person member left becomes one; a shared space nobody of this instance is left in goes.
-- +goose StatementBegin
CREATE TRIGGER users_leave_spaces BEFORE DELETE ON users BEGIN
    DELETE FROM spaces WHERE kind != 'personal' AND id IN (SELECT space_id FROM space_members WHERE user_id = OLD.id)
        AND NOT EXISTS (SELECT 1 FROM space_members m WHERE m.space_id = spaces.id AND m.user_id IS NOT NULL AND m.user_id != OLD.id);
    UPDATE space_members SET role = 'owner' WHERE id IN (
        SELECT (SELECT n.id FROM space_members n WHERE n.space_id = m.space_id AND n.user_id IS NOT NULL AND n.user_id != OLD.id
                ORDER BY n.position, n.id LIMIT 1)
        FROM space_members m WHERE m.user_id = OLD.id AND m.role = 'owner'
            AND NOT EXISTS (SELECT 1 FROM space_members o WHERE o.space_id = m.space_id AND o.role = 'owner' AND o.user_id != OLD.id));
    UPDATE space_members SET name = OLD.name, role = NULL WHERE user_id = OLD.id;
END;
-- +goose StatementEnd

COMMIT;

PRAGMA foreign_keys = ON;

-- +goose Down
-- The way back is the snapshot taken before migrating (<db>.pre-migrate-12).
-- Fails on purpose, its message the way: "no such table: restore_the_pre_migrate_snapshot".
SELECT 1 FROM restore_the_pre_migrate_snapshot;
