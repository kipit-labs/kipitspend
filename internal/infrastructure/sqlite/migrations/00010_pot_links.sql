-- +goose Up
-- A group's share links: people without an account read the group through one until it expires or goes. Only the
-- SHA-256 of the token is kept.
CREATE TABLE pot_links (
    id         TEXT PRIMARY KEY,
    pot_id     TEXT NOT NULL REFERENCES pots (id) ON DELETE CASCADE,
    token_hash BLOB NOT NULL UNIQUE,
    created_by TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
) STRICT;

CREATE INDEX pot_links_pot ON pot_links (pot_id, expires_at);

-- +goose Down
DROP TABLE pot_links;
