package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

func Open(path string) (*sql.DB, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("database path is required")
	}
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)

	for _, pragma := range []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA busy_timeout = 5000",
	} {
		if _, err := conn.Exec(pragma); err != nil {
			conn.Close()
			return nil, fmt.Errorf("configure sqlite: %w", err)
		}
	}
	if path != ":memory:" {
		if _, err := conn.Exec("PRAGMA journal_mode = WAL"); err != nil {
			conn.Close()
			return nil, fmt.Errorf("enable sqlite WAL: %w", err)
		}
	}
	return conn, nil
}

type migration struct {
	id   int
	name string
	sql  string
}

var migrations = []migration{
	{1, "initial_schema", `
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
    content_json TEXT NOT NULL DEFAULT '[]',
    content_text TEXT NOT NULL DEFAULT '',
    position     INTEGER NOT NULL DEFAULT 0,
    created_at   TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK ((is_root = 1 AND parent_id IS NULL) OR (is_root = 0 AND parent_id IS NOT NULL))
);
CREATE UNIQUE INDEX idx_documents_single_root ON documents(workspace_id) WHERE is_root = 1;
CREATE INDEX idx_documents_workspace_parent_pos ON documents(workspace_id, parent_id, position);

CREATE VIRTUAL TABLE documents_fts USING fts5(
    doc_id UNINDEXED,
    workspace_id UNINDEXED,
    title,
    content_text,
    tokenize = 'unicode61'
);

CREATE TRIGGER documents_fts_insert AFTER INSERT ON documents BEGIN
    INSERT INTO documents_fts(doc_id, workspace_id, title, content_text)
    VALUES (NEW.id, NEW.workspace_id, NEW.title, NEW.content_text);
END;

CREATE TRIGGER documents_fts_update AFTER UPDATE OF title, content_text ON documents BEGIN
    DELETE FROM documents_fts WHERE doc_id = OLD.id;
    INSERT INTO documents_fts(doc_id, workspace_id, title, content_text)
    VALUES (NEW.id, NEW.workspace_id, NEW.title, NEW.content_text);
END;

CREATE TRIGGER documents_fts_delete AFTER DELETE ON documents BEGIN
    DELETE FROM documents_fts WHERE doc_id = OLD.id;
END;
`},
	{2, "add_document_icon", `
ALTER TABLE documents ADD COLUMN icon TEXT NOT NULL DEFAULT '';
`},
	{3, "add_workspace_icon_and_color", `
ALTER TABLE workspaces ADD COLUMN icon TEXT NOT NULL DEFAULT '';
ALTER TABLE workspaces ADD COLUMN color TEXT NOT NULL DEFAULT '';
`},
	{4, "add_document_trash", `
ALTER TABLE documents ADD COLUMN deleted_at TEXT;
CREATE INDEX idx_documents_workspace_deleted ON documents(workspace_id, deleted_at);
`},
	{5, "add_api_keys", `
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
`},
}

func Migrate(ctx context.Context, conn *sql.DB) error {
	if _, err := conn.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS schema_migrations (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);`); err != nil {
		return fmt.Errorf("create migration table: %w", err)
	}

	for _, m := range migrations {
		var exists int
		err := conn.QueryRowContext(ctx, "SELECT 1 FROM schema_migrations WHERE id = ?", m.id).Scan(&exists)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check migration %d: %w", m.id, err)
		}
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, m.sql); err == nil {
			_, err = tx.ExecContext(ctx, "INSERT INTO schema_migrations (id, name) VALUES (?, ?)", m.id, m.name)
		}
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("apply migration %d (%s): %w", m.id, m.name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.id, err)
		}
	}
	return nil
}
