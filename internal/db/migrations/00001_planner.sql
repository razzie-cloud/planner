-- +goose Up
CREATE TABLE board_types (
    owner uuid NOT NULL,
    id uuid NOT NULL,
    name text NOT NULL,
    description text NOT NULL,
    columns jsonb NOT NULL,
    PRIMARY KEY (owner, id)
);
CREATE TABLE boards (
    owner uuid NOT NULL,
    id uuid NOT NULL,
    data jsonb NOT NULL,
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (owner, id)
);
CREATE INDEX boards_owner_created ON boards (owner, created_at DESC, id DESC);
-- +goose Down
DROP TABLE boards;
DROP TABLE board_types;
