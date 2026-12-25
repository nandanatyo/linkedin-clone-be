-- +goose Up
-- +goose StatementBegin
-- Likes and connections are soft-deleted, so a plain UNIQUE constraint kept
-- users from liking a post again or reconnecting after a removal.
ALTER TABLE likes DROP CONSTRAINT likes_user_id_post_id_key;
CREATE UNIQUE INDEX idx_likes_user_post_active ON likes(user_id, post_id)
    WHERE deleted_at IS NULL;

ALTER TABLE connections DROP CONSTRAINT connections_requester_id_addressee_id_key;
CREATE UNIQUE INDEX idx_connections_requester_addressee_active ON connections(requester_id, addressee_id)
    WHERE deleted_at IS NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- The old constraints also cover soft-deleted rows, so those have to go first.
DELETE FROM likes WHERE deleted_at IS NOT NULL;
DROP INDEX idx_likes_user_post_active;
ALTER TABLE likes ADD CONSTRAINT likes_user_id_post_id_key UNIQUE (user_id, post_id);

DELETE FROM connections WHERE deleted_at IS NOT NULL;
DROP INDEX idx_connections_requester_addressee_active;
ALTER TABLE connections ADD CONSTRAINT connections_requester_id_addressee_id_key UNIQUE (requester_id, addressee_id);
-- +goose StatementEnd
