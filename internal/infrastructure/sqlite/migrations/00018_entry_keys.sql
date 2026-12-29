-- +goose Up
-- The key an entry was sent with, and the entry it made: sent again after a lost answer, it is not added twice, nor
-- once it was deleted (no foreign key on entry_id).
CREATE TABLE entry_keys (
    space_id TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    key      TEXT NOT NULL,
    entry_id TEXT NOT NULL,
    PRIMARY KEY (space_id, key)
) STRICT, WITHOUT ROWID;

-- +goose Down
DROP TABLE entry_keys;
