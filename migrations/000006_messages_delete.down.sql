DROP INDEX IF EXISTS idx_messages_deleted_by;
ALTER TABLE messages DROP COLUMN deleted_by_sender_at;
ALTER TABLE messages DROP COLUMN deleted_by_recipient_at;
