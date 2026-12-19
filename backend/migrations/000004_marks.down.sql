DROP INDEX IF EXISTS idx_documents_content_mark;
DROP INDEX IF EXISTS idx_documents_title_mark;
DROP INDEX IF EXISTS idx_documents_title_unique;
-- SQLite cannot DROP COLUMN on older versions reliably; leave columns if present.
