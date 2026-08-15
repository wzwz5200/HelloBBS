ALTER TABLE messages ADD COLUMN deleted_by_sender_at TIMESTAMPTZ;
ALTER TABLE messages ADD COLUMN deleted_by_recipient_at TIMESTAMPTZ;
CREATE INDEX idx_messages_deleted_by ON messages (deleted_by_sender_at, deleted_by_recipient_at);
