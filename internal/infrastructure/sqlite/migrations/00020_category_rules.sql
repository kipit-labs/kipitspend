-- +goose Up
-- A space's category rules: an entry whose note has note in it goes to category_id, the first by position that does.
-- A rule's kind is its category's, and it goes with it.
CREATE TABLE category_rules (
    id          TEXT PRIMARY KEY,
    space_id    TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    category_id TEXT NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    note        TEXT NOT NULL,
    position    INTEGER NOT NULL
) STRICT;
CREATE INDEX category_rules_space ON category_rules (space_id, position);

-- +goose Down
DROP TABLE category_rules;
