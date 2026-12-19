-- Document mark tiers (0=none, 1=标记, 2=二次标记, 3=三次标记) and unique title.

ALTER TABLE documents ADD COLUMN title_mark INTEGER NOT NULL DEFAULT 0;
ALTER TABLE documents ADD COLUMN content_mark INTEGER NOT NULL DEFAULT 0;

-- Resolve duplicate titles before unique index (append short id suffix).
UPDATE documents
SET title = title || ' #' || substr(id, 1, 8)
WHERE id IN (
  SELECT d.id FROM documents d
  WHERE EXISTS (
    SELECT 1 FROM documents d2
    WHERE d2.title = d.title AND d2.rowid < d.rowid
  )
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_documents_title_unique ON documents(title);
CREATE INDEX IF NOT EXISTS idx_documents_title_mark ON documents(title_mark);
CREATE INDEX IF NOT EXISTS idx_documents_content_mark ON documents(content_mark);
