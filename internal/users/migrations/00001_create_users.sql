-- The accounts. IF NOT EXISTS: a database whose tables were created before goose kept track of them is adopted as
-- it is.

-- +goose Up
CREATE TABLE IF NOT EXISTS users (
    id         UUID        NOT NULL,
    name       TEXT,
    -- One account per email (see users_email_key)
    email      TEXT,
    -- A bcrypt hash
    password   TEXT,
    age        INTEGER,
    created_at TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ(6) NOT NULL,
    -- Incremented by every update
    version    INTEGER     NOT NULL DEFAULT 0,

    CONSTRAINT users_pkey PRIMARY KEY (id)
);

CREATE INDEX IF NOT EXISTS users_name_idx ON users (name);

-- A unique index, so that two signups (or email changes) racing for one email cannot both take it
DROP INDEX IF EXISTS users_email_idx;
CREATE UNIQUE INDEX IF NOT EXISTS users_email_key ON users (email);

-- +goose Down
DROP TABLE users;
