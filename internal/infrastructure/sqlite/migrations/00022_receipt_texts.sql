-- +goose Up
-- What was read on a receipt's photo, by the photo's id, and its key to search in. It is the photo's: it goes with its
-- file (loose_receipts), and is there again when Undo puts the entry back. With its space, or its account, it goes at once.
CREATE TABLE receipt_texts (
    receipt_id TEXT PRIMARY KEY,
    space_id   TEXT NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    text       TEXT NOT NULL,
    text_key   TEXT NOT NULL
) STRICT;
CREATE INDEX receipt_texts_space ON receipt_texts (space_id);

-- +goose Down
DROP TABLE receipt_texts;
