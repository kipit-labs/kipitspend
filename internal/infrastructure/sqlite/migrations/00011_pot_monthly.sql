-- +goose Up
-- Whether a group is read month by month: any group but a trip, until its members choose.
ALTER TABLE pots ADD COLUMN monthly INTEGER NOT NULL DEFAULT 1 CHECK (monthly IN (0, 1));
UPDATE pots SET monthly = 0 WHERE kind = 'trip';

-- +goose Down
ALTER TABLE pots DROP COLUMN monthly;
