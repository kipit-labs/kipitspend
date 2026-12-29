-- +goose Up
-- The daily exchange rates fetched, nobody's: the one that holds on date is of_date's, the last day that had one.
CREATE TABLE day_rates (
    from_currency TEXT NOT NULL,
    to_currency   TEXT NOT NULL,
    date          TEXT NOT NULL,
    of_date       TEXT NOT NULL,
    rate          TEXT NOT NULL,
    fetched_at    TEXT NOT NULL,
    PRIMARY KEY (from_currency, to_currency, date)
) STRICT, WITHOUT ROWID;

-- +goose Down
DROP TABLE day_rates;
