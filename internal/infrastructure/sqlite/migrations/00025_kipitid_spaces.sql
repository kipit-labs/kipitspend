-- +goose Up
-- The space kipitid holds that a shared space is this app's part of: NULL for one of the app's own. kipitid's sync
-- writes its name, kind, dates, closed_at and members; the money, the parts and the guests stay the app's.
ALTER TABLE spaces ADD COLUMN kipitid_space TEXT;
CREATE UNIQUE INDEX spaces_kipitid ON spaces (kipitid_space);
-- 1 for a space made in another app and not used here yet: the switcher leaves it out.
ALTER TABLE spaces ADD COLUMN waiting INTEGER NOT NULL DEFAULT 0 CHECK (waiting IN (0, 1));
-- Whom a guest was, or is about to be: when kipitid has them in the space, they take their place and history (back).
ALTER TABLE space_members ADD COLUMN was_user_id TEXT REFERENCES users (id) ON DELETE SET NULL;
CREATE INDEX space_members_was ON space_members (was_user_id) WHERE was_user_id IS NOT NULL;

-- Whatever adds the first entry, the space is used.
-- +goose StatementBegin
CREATE TRIGGER entries_use_space AFTER INSERT ON entries BEGIN
    UPDATE spaces SET waiting = 0 WHERE id = NEW.space_id AND waiting = 1;
END;
-- +goose StatementEnd

-- As in 00013, but for kipitid's spaces: who owns one and whether it goes is kipitid's to say.
DROP TRIGGER users_leave_spaces;
-- +goose StatementBegin
CREATE TRIGGER users_leave_spaces BEFORE DELETE ON users BEGIN
    DELETE FROM spaces WHERE kind != 'personal' AND kipitid_space IS NULL
        AND id IN (SELECT space_id FROM space_members WHERE user_id = OLD.id)
        AND NOT EXISTS (SELECT 1 FROM space_members m WHERE m.space_id = spaces.id AND m.user_id IS NOT NULL AND m.user_id != OLD.id);
    UPDATE space_members SET role = 'owner' WHERE id IN (
        SELECT (SELECT n.id FROM space_members n WHERE n.space_id = m.space_id AND n.user_id IS NOT NULL AND n.user_id != OLD.id
                ORDER BY n.position, n.id LIMIT 1)
        FROM space_members m JOIN spaces s ON s.id = m.space_id AND s.kipitid_space IS NULL
        WHERE m.user_id = OLD.id AND m.role = 'owner'
            AND NOT EXISTS (SELECT 1 FROM space_members o WHERE o.space_id = m.space_id AND o.role = 'owner' AND o.user_id != OLD.id));
    UPDATE space_members SET name = OLD.name, role = NULL WHERE user_id = OLD.id;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER users_leave_spaces;
-- +goose StatementBegin
CREATE TRIGGER users_leave_spaces BEFORE DELETE ON users BEGIN
    DELETE FROM spaces WHERE kind != 'personal' AND id IN (SELECT space_id FROM space_members WHERE user_id = OLD.id)
        AND NOT EXISTS (SELECT 1 FROM space_members m WHERE m.space_id = spaces.id AND m.user_id IS NOT NULL AND m.user_id != OLD.id);
    UPDATE space_members SET role = 'owner' WHERE id IN (
        SELECT (SELECT n.id FROM space_members n WHERE n.space_id = m.space_id AND n.user_id IS NOT NULL AND n.user_id != OLD.id
                ORDER BY n.position, n.id LIMIT 1)
        FROM space_members m WHERE m.user_id = OLD.id AND m.role = 'owner'
            AND NOT EXISTS (SELECT 1 FROM space_members o WHERE o.space_id = m.space_id AND o.role = 'owner' AND o.user_id != OLD.id));
    UPDATE space_members SET name = OLD.name, role = NULL WHERE user_id = OLD.id;
END;
-- +goose StatementEnd
DROP TRIGGER entries_use_space;
DROP INDEX space_members_was;
ALTER TABLE space_members DROP COLUMN was_user_id;
ALTER TABLE spaces DROP COLUMN waiting;
DROP INDEX spaces_kipitid;
ALTER TABLE spaces DROP COLUMN kipitid_space;
