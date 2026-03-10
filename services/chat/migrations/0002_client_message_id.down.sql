DROP INDEX IF EXISTS idx_messages_client_msg_id;

ALTER TABLE messages
  DROP COLUMN IF EXISTS client_msg_id;
