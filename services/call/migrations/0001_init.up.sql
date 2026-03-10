CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE IF NOT EXISTS call_rooms (
  id UUID PRIMARY KEY,
  chat_id UUID,
  created_by UUID NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  ended_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS call_participants (
  room_id UUID NOT NULL REFERENCES call_rooms(id) ON DELETE CASCADE,
  user_id UUID NOT NULL,
  joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  left_at TIMESTAMPTZ,
  PRIMARY KEY (room_id, user_id)
);

CREATE TABLE IF NOT EXISTS call_summaries (
  room_id UUID NOT NULL REFERENCES call_rooms(id) ON DELETE CASCADE,
  user_id UUID NOT NULL,
  summary_text TEXT NOT NULL,
  todo_json JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (room_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_call_rooms_chat_id ON call_rooms(chat_id);
CREATE INDEX IF NOT EXISTS idx_call_participants_room_id ON call_participants(room_id);
