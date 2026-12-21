CREATE TABLE task_outbox (
    task_id UUID PRIMARY KEY REFERENCES tasks (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_task_outbox_next_attempt ON task_outbox (next_attempt_at, created_at);