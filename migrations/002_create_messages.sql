-- File: migrations/002_create_messages.sql
CREATE TABLE
    IF NOT EXISTS messages (
        id TEXT PRIMARY KEY DEFAULT gen_random_uuid (),
        room_id TEXT NOT NULL,
        username TEXT NOT NULL,
        content TEXT NOT NULL,
        created_at TIMESTAMPTZ NOT NULL DEFAULT NOW ()
    );

CREATE INDEX idx_messages_room ON messages (room_id, created_at);

CREATE INDEX idx_messages_created ON messages (created_at DESC);