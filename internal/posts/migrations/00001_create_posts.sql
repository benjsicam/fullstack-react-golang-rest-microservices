-- The posts. IF NOT EXISTS: a database whose tables were created before goose kept track of them is adopted as it is.

-- +goose Up
CREATE TABLE IF NOT EXISTS posts (
    id         UUID        NOT NULL,
    title      TEXT        NOT NULL,
    body       TEXT,
    published  BOOLEAN,
    -- The author: a user of users-svc
    author     UUID,
    created_at TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ(6) NOT NULL,
    -- Incremented by every update
    version    INTEGER     NOT NULL DEFAULT 0,

    CONSTRAINT posts_pkey PRIMARY KEY (id)
);

CREATE INDEX IF NOT EXISTS posts_title_idx ON posts (title);
CREATE INDEX IF NOT EXISTS posts_published_idx ON posts (published);
CREATE INDEX IF NOT EXISTS posts_author_idx ON posts (author);

-- +goose Down
DROP TABLE posts;
