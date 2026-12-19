-- Phase 4 collections and export tasks

CREATE TABLE IF NOT EXISTS collections (
    id TEXT PRIMARY KEY NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS collection_items (
    id TEXT PRIMARY KEY NOT NULL,
    collection_id TEXT NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
    document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE RESTRICT,
    sort_order INTEGER NOT NULL DEFAULT 0,
    chapter_title TEXT,
    included INTEGER NOT NULL DEFAULT 1 CHECK (included IN (0, 1)),
    UNIQUE (collection_id, document_id)
);

CREATE INDEX IF NOT EXISTS idx_collection_items_collection ON collection_items(collection_id);

CREATE TABLE IF NOT EXISTS export_tasks (
    id TEXT PRIMARY KEY NOT NULL,
    collection_id TEXT REFERENCES collections(id) ON DELETE SET NULL,
    format TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending','running','succeeded','failed')),
    output_path TEXT,
    error_message TEXT,
    created_at TEXT NOT NULL,
    finished_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_export_tasks_created ON export_tasks(created_at);
