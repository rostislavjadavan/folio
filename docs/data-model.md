# Data Model (SQLite)

All schema changes are applied sequentially on startup by `internal/db/db.go` and recorded in `schema_migrations`. Shipped migrations are immutable; new schema changes append the next integer ID.

## Current Schema

```sql
CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE COLLATE NOCASE,
    password_hash TEXT NOT NULL,
    created_at    TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_sessions_user_id ON sessions(user_id);

CREATE TABLE workspaces (
    id         TEXT PRIMARY KEY,
    owner_id   TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name       TEXT NOT NULL CHECK (length(trim(name)) > 0),
    icon       TEXT NOT NULL DEFAULT '',
    color      TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_workspaces_owner_id ON workspaces(owner_id);

CREATE TABLE documents (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    parent_id    TEXT REFERENCES documents(id) ON DELETE CASCADE,
    is_root      INTEGER NOT NULL DEFAULT 0 CHECK (is_root IN (0, 1)),
    title        TEXT NOT NULL DEFAULT 'Untitled',
    icon         TEXT NOT NULL DEFAULT '',
    content_json TEXT NOT NULL DEFAULT '[]',
    content_text TEXT NOT NULL DEFAULT '',
    position     INTEGER NOT NULL DEFAULT 0,
    deleted_at   TEXT,
    created_at   TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK ((is_root = 1 AND parent_id IS NULL) OR (is_root = 0 AND parent_id IS NOT NULL))
);
CREATE UNIQUE INDEX idx_documents_single_root ON documents(workspace_id) WHERE is_root = 1;
CREATE INDEX idx_documents_workspace_parent_pos ON documents(workspace_id, parent_id, position);
CREATE INDEX idx_documents_workspace_deleted ON documents(workspace_id, deleted_at);

CREATE TABLE api_keys (
    id             TEXT PRIMARY KEY,
    user_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name           TEXT NOT NULL CHECK (length(trim(name)) > 0),
    key_prefix     TEXT NOT NULL,
    key_hash       TEXT NOT NULL UNIQUE,
    allow_api      INTEGER NOT NULL DEFAULT 0 CHECK (allow_api IN (0, 1)),
    allow_mcp      INTEGER NOT NULL DEFAULT 0 CHECK (allow_mcp IN (0, 1)),
    permission     TEXT NOT NULL CHECK (permission IN ('read', 'write')),
    all_workspaces INTEGER NOT NULL DEFAULT 0 CHECK (all_workspaces IN (0, 1)),
    last_used_at   TEXT,
    created_at     TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (allow_api = 1 OR allow_mcp = 1)
);
CREATE INDEX idx_api_keys_user_id ON api_keys(user_id);

CREATE TABLE api_key_workspaces (
    api_key_id   TEXT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    PRIMARY KEY (api_key_id, workspace_id)
);
CREATE INDEX idx_api_key_workspaces_workspace_id ON api_key_workspaces(workspace_id);
```

## Full-Text Search (FTS5)

```sql
CREATE VIRTUAL TABLE documents_fts USING fts5(
    doc_id UNINDEXED,
    workspace_id UNINDEXED,
    title,
    content_text,
    tokenize = 'unicode61'
);
```

- **Sync triggers:** `AFTER INSERT`, `AFTER UPDATE OF title, content_text`, and `AFTER DELETE` on `documents` maintain `documents_fts` during normal single-row mutations.
- **Explicit transactional maintenance:** Because SQLite `ON DELETE CASCADE` does not fire triggers and soft-deleted pages remain in `documents`, repositories explicitly clean up or re-insert `documents_fts` rows during:
  - Document soft-delete into Trash (`documents.Delete`) — removes trashed subtree from FTS5.
  - Document restore (`documents.Restore`) — re-inserts restored subtree into FTS5.
  - Permanent delete, Empty Trash, 30-day purge, workspace deletion, and account deletion — removes affected `doc_id`s from FTS5.
- **Query safety:** Search queries tokenize user input into safe quoted FTS5 prefix tokens (`"term"*`), join against `documents d ON d.id = documents_fts.doc_id`, filter `d.workspace_id = ? AND d.deleted_at IS NULL`, and rank by `bm25(documents_fts, 0.0, 0.0, 5.0, 1.0)` (5x title weight).

## Migration History

| ID | Name | Summary |
|---|---|---|
| `1` | `initial_schema` | `users`, `sessions`, `workspaces`, `documents`, single-root index, `documents_fts` + triggers |
| `2` | `add_document_icon` | Adds `documents.icon TEXT NOT NULL DEFAULT ''` |
| `3` | `add_workspace_icon_and_color` | Adds `workspaces.icon` and `workspaces.color` |
| `4` | `add_document_trash` | Adds nullable `documents.deleted_at TEXT` and `idx_documents_workspace_deleted` |
| `5` | `add_api_keys` | Adds `api_keys` (SHA-256 hashed Bearer keys with API/MCP, read/write, and all-workspaces flags) and `api_key_workspaces` join table |
