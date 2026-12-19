-- +goose Up
-- A shared space's templates: who pays (NULL: the pot), the members the expense is for (a JSON array of member ids,
-- all for []) and the rule it is shared by (NULL: the weights). A member a template pays with can't be removed, as for
-- entries; a deleted rule leaves the weights.
ALTER TABLE recurring ADD COLUMN member_id TEXT REFERENCES space_members (id);
ALTER TABLE recurring ADD COLUMN for_members TEXT NOT NULL DEFAULT '[]';
ALTER TABLE recurring ADD COLUMN rule_id TEXT REFERENCES space_rules (id) ON DELETE SET NULL;
CREATE INDEX recurring_member ON recurring (member_id);

-- +goose Down
DROP INDEX recurring_member;
ALTER TABLE recurring DROP COLUMN rule_id;
ALTER TABLE recurring DROP COLUMN for_members;
ALTER TABLE recurring DROP COLUMN member_id;
