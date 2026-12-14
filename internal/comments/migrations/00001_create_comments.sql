-- The comments. IF NOT EXISTS: a database whose tables were created before goose kept track of them is adopted as
-- it is.

-- +goose Up
CREATE TABLE IF NOT EXISTS comments (
    id         UUID        NOT NULL,
    text       TEXT,
    -- The author: a user of users-svc
    author     UUID,
    -- The post: a post of posts-svc
    post       UUID,
    created_at TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ(6) NOT NULL,
    -- Incremented by every update
    version    INTEGER     NOT NULL DEFAULT 0,

    CONSTRAINT comments_pkey PRIMARY KEY (id)
);

CREATE INDEX IF NOT EXISTS comments_author_idx ON comments (author);
CREATE INDEX IF NOT EXISTS comments_post_idx ON comments (post);

-- +goose Down
DROP TABLE comments;
