-- +goose Up
-- The photo of an entry's receipt as JSON {id, type, width, height}, NULL for none; its file is beside the database or
-- in S3, under that id.
ALTER TABLE entries ADD COLUMN receipt TEXT;

-- The files no entry holds, removed from due_at on. The triggers note an entry's when it gets another or none, or is
-- deleted, cascades included (its space, its account), so no way of deleting one can forget its file. A deleted
-- entry's waits, with what gives it back to that entry alone: Undo puts the entry back with its id.
CREATE TABLE loose_receipts (
    id       TEXT PRIMARY KEY,
    due_at   TEXT NOT NULL,
    space_id TEXT,
    entry_id TEXT,
    receipt  TEXT
) STRICT;

-- +goose StatementBegin
CREATE TRIGGER entries_receipt_changed AFTER UPDATE OF receipt ON entries
WHEN old.receipt IS NOT NULL AND new.receipt IS NOT old.receipt
BEGIN
    INSERT OR REPLACE INTO loose_receipts (id, due_at) VALUES (old.receipt ->> 'id', '');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER entries_receipt_deleted AFTER DELETE ON entries
WHEN old.receipt IS NOT NULL
BEGIN
    INSERT OR REPLACE INTO loose_receipts (id, due_at, space_id, entry_id, receipt)
    VALUES (old.receipt ->> 'id', strftime('%Y-%m-%d %H:%M:%f', 'now', '+10 minutes') || '+00:00', old.space_id, old.id, old.receipt);
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER entries_receipt_deleted;
DROP TRIGGER entries_receipt_changed;
DROP TABLE loose_receipts;
ALTER TABLE entries DROP COLUMN receipt;
