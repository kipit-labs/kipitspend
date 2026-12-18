-- +goose Up
-- A group's entries: money put in, spent (from the pot or paid by a member), or paid from one member, or the pot, to
-- another. Members they name can't be removed (the references are checked at the end of each statement, so deleting
-- a whole group goes through).
CREATE TABLE pot_entries (
    id           TEXT PRIMARY KEY,
    pot_id       TEXT NOT NULL REFERENCES pots (id) ON DELETE CASCADE,
    kind         TEXT NOT NULL CHECK (kind IN ('put_in', 'spent', 'transfer')),
    date         TEXT NOT NULL,
    amount       INTEGER NOT NULL CHECK (amount > 0),
    -- Spent only: one of the group's categories.
    category_id  TEXT REFERENCES pot_categories (id) ON DELETE SET NULL,
    note         TEXT NOT NULL DEFAULT '',
    -- Who put in, who paid what was spent, who paid a transfer; NULL: the pot.
    member_id    TEXT REFERENCES pot_members (id),
    -- A transfer's receiver.
    to_member_id TEXT REFERENCES pot_members (id),
    created_by   TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
) STRICT;

CREATE INDEX pot_entries_pot ON pot_entries (pot_id, date, id);
CREATE INDEX pot_entries_member ON pot_entries (member_id);
CREATE INDEX pot_entries_to ON pot_entries (to_member_id);

-- What each member's part of a spent entry is, set on save by their weights: they add up to its amount.
CREATE TABLE pot_shares (
    pot_entry_id TEXT NOT NULL REFERENCES pot_entries (id) ON DELETE CASCADE,
    member_id    TEXT NOT NULL REFERENCES pot_members (id),
    amount       INTEGER NOT NULL CHECK (amount >= 0),
    PRIMARY KEY (pot_entry_id, member_id)
) STRICT;

CREATE INDEX pot_shares_member ON pot_shares (member_id);

-- A person's own entry for what they put in a group (or got back from it), written by the group.
ALTER TABLE entries ADD COLUMN pot_entry_id TEXT REFERENCES pot_entries (id) ON DELETE CASCADE;
CREATE INDEX entries_pot_entry ON entries (pot_entry_id);

-- +goose Down
DROP INDEX entries_pot_entry;
ALTER TABLE entries DROP COLUMN pot_entry_id;
DROP TABLE pot_shares;
DROP TABLE pot_entries;
