-- +goose Up
-- The articles of a photo as a person corrected them, a JSON array of {name, quantity, price, amount}; NULL while they are
-- those its text says, which the browser finds in it.
ALTER TABLE receipt_texts ADD COLUMN articles TEXT;

-- +goose Down
ALTER TABLE receipt_texts DROP COLUMN articles;
