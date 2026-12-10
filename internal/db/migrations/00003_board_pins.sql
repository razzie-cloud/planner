-- +goose Up
CREATE INDEX boards_owner_pinned_updated ON boards (owner, (data @> '{"pinned":true}') DESC, updated_at DESC, id DESC);

-- +goose Down
DROP INDEX boards_owner_pinned_updated;
