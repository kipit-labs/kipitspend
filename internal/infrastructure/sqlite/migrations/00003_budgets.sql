-- +goose Up
-- A monthly limit per spending category, and one overall (category_id NULL), in the home currency.
CREATE TABLE budgets (
    owner_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    category_id TEXT REFERENCES categories (id) ON DELETE CASCADE,
    month_limit INTEGER NOT NULL CHECK (month_limit > 0)
) STRICT;

-- One per category, one overall: NULLs are distinct to a plain unique index.
CREATE UNIQUE INDEX budgets_owner_category ON budgets (owner_id, ifnull(category_id, ''));

-- +goose Down
DROP TABLE budgets;
