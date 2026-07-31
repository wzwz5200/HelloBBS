CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX idx_threads_title_trgm ON threads USING gin (title gin_trgm_ops);
CREATE INDEX idx_threads_content_trgm ON threads USING gin (content gin_trgm_ops);
