-- +goose Up
-- A group's rules: what the members a spent entry is for owe, by brackets of its amount, instead of their weights.
CREATE TABLE pot_rules (
    id         TEXT PRIMARY KEY,
    pot_id     TEXT NOT NULL REFERENCES pots (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    -- JSON [{upTo, bp}]: limits in minor units going up, the last 0 (open); basis points.
    brackets   TEXT NOT NULL,
    is_default INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
    position   INTEGER NOT NULL,
    created_at TEXT NOT NULL
) STRICT;

CREATE INDEX pot_rules_pot ON pot_rules (pot_id, position);

-- The rule a spent entry was shared by; its shares stay when the rule goes.
ALTER TABLE pot_entries ADD COLUMN rule_id TEXT REFERENCES pot_rules (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE pot_entries DROP COLUMN rule_id;
DROP TABLE pot_rules;
