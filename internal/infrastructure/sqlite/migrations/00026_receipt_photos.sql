-- +goose Up
-- An entry has several photos of its receipt, in the order they were added: a JSON array of what was one
-- {id, type, width, height, key}, NULL for none.
DROP TRIGGER entries_receipt_deleted;
DROP TRIGGER entries_receipt_changed;
ALTER TABLE entries RENAME COLUMN receipt TO receipts;
UPDATE entries SET receipts = json_array(json(receipts)) WHERE receipts IS NOT NULL;

-- As in 00021, for each photo the entry loses.
-- +goose StatementBegin
CREATE TRIGGER entries_receipts_changed AFTER UPDATE OF receipts ON entries
WHEN old.receipts IS NOT NULL AND new.receipts IS NOT old.receipts
BEGIN
    INSERT OR REPLACE INTO loose_receipts (id, due_at)
    SELECT o.value ->> 'id', '' FROM json_each(old.receipts) o
    WHERE o.value ->> 'id' NOT IN (SELECT n.value ->> 'id' FROM json_each(new.receipts) n);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER entries_receipts_deleted AFTER DELETE ON entries
WHEN old.receipts IS NOT NULL
BEGIN
    INSERT OR REPLACE INTO loose_receipts (id, due_at, space_id, entry_id, receipt)
    SELECT o.value ->> 'id', strftime('%Y-%m-%d %H:%M:%f', 'now', '+10 minutes') || '+00:00', old.space_id, old.id, o.value
    FROM json_each(old.receipts) o;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER entries_receipts_deleted;
DROP TRIGGER entries_receipts_changed;
-- One photo an entry: the first stays, the others' files go.
INSERT OR REPLACE INTO loose_receipts (id, due_at)
SELECT o.value ->> 'id', '' FROM entries e, json_each(e.receipts) o WHERE o.key > 0;
UPDATE entries SET receipts = receipts -> 0 WHERE receipts IS NOT NULL;
ALTER TABLE entries RENAME COLUMN receipts TO receipt;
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
