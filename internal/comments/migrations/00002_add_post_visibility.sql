-- Whether each comment's post is a draft, and who wrote the post, as posts-svc last said: the comments of a draft
-- are its author's alone to read, as the draft is. The gateway keeps them current (SetPostVisibility). Comments from
-- before this migration count as on published posts until their post is next published or unpublished.

-- +goose Up
ALTER TABLE comments ADD COLUMN IF NOT EXISTS post_draft BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE comments ADD COLUMN IF NOT EXISTS post_author UUID;

-- +goose Down
ALTER TABLE comments DROP COLUMN IF EXISTS post_author;
ALTER TABLE comments DROP COLUMN IF EXISTS post_draft;
