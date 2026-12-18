-- +goose Up
-- Groups: a common pot that members put money into and spend from. The tables are pots: groups is an SQL keyword,
-- and user_groups the accounts' table. A group is seen by its members only.
CREATE TABLE pots (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('couple', 'flat', 'trip', 'other')),
    currency   TEXT NOT NULL,
    -- Optional dates (YYYY-MM-DD) and budget (minor units of currency, 0 for none).
    starts     TEXT,
    ends       TEXT,
    budget     INTEGER NOT NULL DEFAULT 0 CHECK (budget >= 0),
    closed_at  TEXT,
    created_at TEXT NOT NULL
) STRICT;

-- A member is a person of this instance (user_id), or a guest by name; one who leaves or deletes their account stays
-- as a guest, so the group's history keeps them.
CREATE TABLE pot_members (
    id          TEXT PRIMARY KEY,
    pot_id      TEXT NOT NULL REFERENCES pots (id) ON DELETE CASCADE,
    user_id     TEXT REFERENCES users (id) ON DELETE SET NULL,
    -- A guest's name; a person's at the time they joined, kept when they go.
    name        TEXT NOT NULL,
    -- Their part: what they should put in is the spent × weight / all weights.
    weight      INTEGER NOT NULL CHECK (weight BETWEEN 1 AND 100),
    -- The person's own: the category and rate of the entries the group writes for them (NULL: their Shared one, no rate).
    category_id TEXT REFERENCES categories (id) ON DELETE SET NULL,
    rate        TEXT,
    position    INTEGER NOT NULL,
    created_at  TEXT NOT NULL
) STRICT;

CREATE INDEX pot_members_pot ON pot_members (pot_id, position);
CREATE UNIQUE INDEX pot_members_user ON pot_members (pot_id, user_id) WHERE user_id IS NOT NULL;
CREATE INDEX pot_members_of ON pot_members (user_id);

-- A group's own expense categories, seeded like a person's.
CREATE TABLE pot_categories (
    id       TEXT PRIMARY KEY,
    pot_id   TEXT NOT NULL REFERENCES pots (id) ON DELETE CASCADE,
    name     TEXT NOT NULL,
    icon     TEXT NOT NULL,
    colour   TEXT NOT NULL,
    position INTEGER NOT NULL
) STRICT;

CREATE INDEX pot_categories_pot ON pot_categories (pot_id, position);

-- A deleted account stays a guest by their last name; a group nobody of this instance is left in goes.
-- +goose StatementBegin
CREATE TRIGGER users_delete_pots BEFORE DELETE ON users BEGIN
    DELETE FROM pots WHERE id IN (SELECT pot_id FROM pot_members WHERE user_id = OLD.id)
        AND NOT EXISTS (SELECT 1 FROM pot_members m WHERE m.pot_id = pots.id AND m.user_id IS NOT NULL AND m.user_id != OLD.id);
    UPDATE pot_members SET name = OLD.name, category_id = NULL, rate = NULL WHERE user_id = OLD.id;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER users_delete_pots;
DROP TABLE pot_categories;
DROP TABLE pot_members;
DROP TABLE pots;
