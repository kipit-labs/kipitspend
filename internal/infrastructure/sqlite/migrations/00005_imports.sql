-- +goose Up
-- The column mapping of each CSV header a person imported, so the next file from the same bank skips that step.
CREATE TABLE import_mappings (
    owner_id   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    header_key TEXT NOT NULL,
    -- The web app's, as it sent it: JSON.
    mapping    TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (owner_id, header_key)
) STRICT;

-- +goose Down
DROP TABLE import_mappings;
