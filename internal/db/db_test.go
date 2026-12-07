package db

import (
	"context"
	"testing"
)

func TestMigrateAndConstraints(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	ctx := context.Background()
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// Idempotent second run.
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("second migrate: %v", err)
	}

	// Insert user, workspace, root doc, and verify single-root uniqueness & FTS5 trigger.
	if _, err := conn.ExecContext(ctx, `INSERT INTO users (id, username, password_hash) VALUES ('u1', 'Alice', 'hash')`); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO users (id, username, password_hash) VALUES ('u2', 'alice', 'hash')`); err == nil {
		t.Fatal("expected case-insensitive username uniqueness error")
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO workspaces (id, owner_id, name) VALUES ('w1', 'u1', 'Personal')`); err != nil {
		t.Fatalf("insert workspace: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO documents (id, workspace_id, parent_id, is_root, title, content_json, content_text, position)
		VALUES ('d1', 'w1', NULL, 1, 'Home', '[]', 'Welcome to kibinotes notes', 0)
	`); err != nil {
		t.Fatalf("insert root doc: %v", err)
	}
	// Reject second root in same workspace.
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO documents (id, workspace_id, parent_id, is_root, title, content_json, content_text, position)
		VALUES ('d2', 'w1', NULL, 1, 'Another Root', '[]', '', 0)
	`); err == nil {
		t.Fatal("expected single-root unique index violation")
	}
	// Reject non-root with NULL parent_id.
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO documents (id, workspace_id, parent_id, is_root, title, content_json, content_text, position)
		VALUES ('d3', 'w1', NULL, 0, 'Orphan', '[]', '', 0)
	`); err == nil {
		t.Fatal("expected check constraint violation for non-root doc with null parent")
	}
	// Verify FTS5 indexed the root doc.
	var matchedID string
	if err := conn.QueryRowContext(ctx, `SELECT doc_id FROM documents_fts WHERE documents_fts MATCH 'kibinotes'`).Scan(&matchedID); err != nil {
		t.Fatalf("fts query: %v", err)
	}
	if matchedID != "d1" {
		t.Fatalf("expected FTS match d1, got %q", matchedID)
	}
}
