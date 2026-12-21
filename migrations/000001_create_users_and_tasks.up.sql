CREATE TABLE users (
    id UUID PRIMARY KEY,
    login TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL
);

CREATE TABLE tasks (
    id UUID PRIMARY KEY,
    code BYTEA NOT NULL,
    language TEXT NOT NULL,
    status TEXT NOT NULL CHECK (
        status IN ('in_progress', 'ready')
    ),
    result BYTEA NOT NULL DEFAULT ''
);