-- +goose Up
-- The icon a payment method shows, one of internal/usecase/methods' Icons.
ALTER TABLE payment_methods ADD COLUMN icon TEXT NOT NULL DEFAULT 'credit-card';

-- +goose Down
ALTER TABLE payment_methods DROP COLUMN icon;
