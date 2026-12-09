-- +goose Up
ALTER TABLE boards ADD COLUMN updated_at timestamptz;
UPDATE boards SET updated_at = created_at;
ALTER TABLE boards ALTER COLUMN updated_at SET DEFAULT clock_timestamp();
ALTER TABLE boards ALTER COLUMN updated_at SET NOT NULL;
DROP INDEX boards_owner_created;
CREATE INDEX boards_owner_updated ON boards (owner, updated_at DESC, id DESC);

-- +goose Down
DROP INDEX boards_owner_updated;
CREATE INDEX boards_owner_created ON boards (owner, created_at DESC, id DESC);
ALTER TABLE boards DROP COLUMN updated_at;
