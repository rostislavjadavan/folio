package documents_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"kibinotes/internal/auth"
	"kibinotes/internal/db"
	"kibinotes/internal/documents"
)

func strPtr(s string) *string { return &s }

func TestDocumentsTreeMoveCyclesDeleteAndSearch(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	authSvc := auth.NewService(conn)
	docs := documents.NewRepository(conn)

	alice, err := authSvc.Signup(ctx, "alice", "password123")
	if err != nil {
		t.Fatalf("signup alice: %v", err)
	}
	bob, err := authSvc.Signup(ctx, "bob", "password123")
	if err != nil {
		t.Fatalf("signup bob: %v", err)
	}

	wsID := alice.DefaultWorkspaceID
	rootID := alice.DefaultDocumentID

	// Reject creating non-root document with empty parent.
	if _, err := docs.Create(ctx, alice.User.ID, wsID, "", "Bad"); !errors.Is(err, documents.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for empty parent, got %v", err)
	}

	// Bob cannot read or mutate Alice's workspace documents.
	if _, err := docs.ListTree(ctx, bob.User.ID, wsID); !errors.Is(err, documents.ErrWorkspaceNotFound) {
		t.Fatalf("expected ErrWorkspaceNotFound for Bob, got %v", err)
	}

	// Create tree: root -> [A, B], A -> [A1].
	docA, err := docs.Create(ctx, alice.User.ID, wsID, rootID, "Architecture")
	if err != nil {
		t.Fatalf("create A: %v", err)
	}
	docB, err := docs.Create(ctx, alice.User.ID, wsID, rootID, "Roadmap")
	if err != nil {
		t.Fatalf("create B: %v", err)
	}
	docA1, err := docs.Create(ctx, alice.User.ID, wsID, docA.ID, "SQLite Notes")
	if err != nil {
		t.Fatalf("create A1: %v", err)
	}

	// Root cannot be moved or deleted.
	if err := docs.Move(ctx, alice.User.ID, wsID, rootID, docA.ID, 0); !errors.Is(err, documents.ErrRootImmutable) {
		t.Fatalf("expected ErrRootImmutable on root move, got %v", err)
	}
	if err := docs.Delete(ctx, alice.User.ID, wsID, rootID); !errors.Is(err, documents.ErrRootImmutable) {
		t.Fatalf("expected ErrRootImmutable on root delete, got %v", err)
	}

	// Cycle detection: cannot move A into itself or into descendant A1.
	if err := docs.Move(ctx, alice.User.ID, wsID, docA.ID, docA.ID, 0); !errors.Is(err, documents.ErrCycle) {
		t.Fatalf("expected ErrCycle moving into self, got %v", err)
	}
	if err := docs.Move(ctx, alice.User.ID, wsID, docA.ID, docA1.ID, 0); !errors.Is(err, documents.ErrCycle) {
		t.Fatalf("expected ErrCycle moving into descendant, got %v", err)
	}

	// Reorder B before A under root.
	if err := docs.Move(ctx, alice.User.ID, wsID, docB.ID, rootID, 0); err != nil {
		t.Fatalf("reorder B before A: %v", err)
	}
	tree, err := docs.ListTree(ctx, alice.User.ID, wsID)
	if err != nil {
		t.Fatalf("list tree: %v", err)
	}
	// Check root children order: B at 0, A at 1.
	posByID := map[string]int{}
	for _, item := range tree {
		posByID[item.ID] = item.Position
	}
	if posByID[docB.ID] != 0 || posByID[docA.ID] != 1 {
		t.Fatalf("expected B=0, A=1, got B=%d A=%d", posByID[docB.ID], posByID[docA.ID])
	}

	// Update content, icon & test FTS5 search.
	updated, err := docs.Update(ctx, alice.User.ID, wsID, docA1.ID, documents.UpdateInput{
		Title:       strPtr("SQLite FTS5 Deep Dive"),
		Icon:        strPtr("lucide:database:blue"),
		ContentJSON: strPtr(`[{"type":"paragraph","content":[{"type":"text","text":"Pure Go embedded database."}]}]`),
		ContentText: strPtr("Pure Go embedded database with full text search."),
	})
	if err != nil {
		t.Fatalf("update A1: %v", err)
	}
	if updated.Title != "SQLite FTS5 Deep Dive" {
		t.Fatalf("unexpected title: %q", updated.Title)
	}
	if updated.Icon != "lucide:database:blue" {
		t.Fatalf("expected icon lucide:database:blue, got %q", updated.Icon)
	}

	// Reject invalid icon names.
	if _, err := docs.Update(ctx, alice.User.ID, wsID, docA1.ID, documents.UpdateInput{
		Icon: strPtr("<script>"),
	}); !errors.Is(err, documents.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for invalid icon, got %v", err)
	}

	// Reject invalid JSON.
	if _, err := docs.Update(ctx, alice.User.ID, wsID, docA1.ID, documents.UpdateInput{
		ContentJSON: strPtr("{not json"),
	}); !errors.Is(err, documents.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for invalid JSON, got %v", err)
	}

	results, err := docs.Search(ctx, alice.User.ID, wsID, "embedded database")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 1 || results[0].ID != docA1.ID {
		t.Fatalf("expected 1 search result for A1, got %+v", results)
	}

	// Special FTS characters must not cause syntax error.
	if _, err := docs.Search(ctx, alice.User.ID, wsID, `foo:bar - "baz" (test)*`); err != nil {
		t.Fatalf("search with special chars failed: %v", err)
	}

	// Delete A moves A and A1 to Trash and removes them from active tree and FTS search.
	if err := docs.Delete(ctx, alice.User.ID, wsID, docA.ID); err != nil {
		t.Fatalf("delete A: %v", err)
	}
	if _, err := docs.Get(ctx, alice.User.ID, wsID, docA1.ID); !errors.Is(err, documents.ErrNotFound) {
		t.Fatalf("expected A1 hidden while in trash, got %v", err)
	}
	results, err = docs.Search(ctx, alice.User.ID, wsID, "embedded database")
	if err != nil {
		t.Fatalf("search after delete: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected 0 search results while in trash, got %+v", results)
	}

	trash, err := docs.ListTrash(ctx, alice.User.ID, wsID)
	if err != nil {
		t.Fatalf("list trash: %v", err)
	}
	if len(trash) != 2 {
		t.Fatalf("expected 2 items in trash (A and A1), got %d", len(trash))
	}

	// Restoring child A1 while parent A is still trashed reparents A1 under root and restores FTS.
	restoredA1, err := docs.Restore(ctx, alice.User.ID, wsID, docA1.ID)
	if err != nil {
		t.Fatalf("restore A1: %v", err)
	}
	if restoredA1.ParentID == nil || *restoredA1.ParentID != rootID {
		t.Fatalf("expected restored A1 parent to be root %s, got %v", rootID, restoredA1.ParentID)
	}
	results, err = docs.Search(ctx, alice.User.ID, wsID, "embedded database")
	if err != nil || len(results) != 1 || results[0].ID != docA1.ID {
		t.Fatalf("expected A1 searchable after restore, got %+v (err=%v)", results, err)
	}

	// EmptyTrash removes remaining trashed doc A without touching active docs.
	if err := docs.EmptyTrash(ctx, alice.User.ID, wsID); err != nil {
		t.Fatalf("empty trash: %v", err)
	}
	trash, err = docs.ListTrash(ctx, alice.User.ID, wsID)
	if err != nil || len(trash) != 0 {
		t.Fatalf("expected empty trash, got %d (err=%v)", len(trash), err)
	}
	if _, err := docs.Get(ctx, alice.User.ID, wsID, docA1.ID); err != nil {
		t.Fatalf("expected active A1 untouched after empty trash: %v", err)
	}

	// Verify 30-day automatic purge removes old trashed docs and keeps newer ones.
	docOld, err := docs.Create(ctx, alice.User.ID, wsID, rootID, "Old Trash")
	if err != nil {
		t.Fatalf("create docOld: %v", err)
	}
	docFresh, err := docs.Create(ctx, alice.User.ID, wsID, rootID, "Fresh Trash")
	if err != nil {
		t.Fatalf("create docFresh: %v", err)
	}
	if err := docs.Delete(ctx, alice.User.ID, wsID, docOld.ID); err != nil {
		t.Fatalf("trash docOld: %v", err)
	}
	if err := docs.Delete(ctx, alice.User.ID, wsID, docFresh.ID); err != nil {
		t.Fatalf("trash docFresh: %v", err)
	}
	// Backdate docOld to 31 days ago and docFresh to 10 days ago.
	oldTime := time.Now().UTC().Add(-31 * 24 * time.Hour).Format(time.RFC3339)
	freshTime := time.Now().UTC().Add(-10 * 24 * time.Hour).Format(time.RFC3339)
	if _, err := conn.ExecContext(ctx, `UPDATE documents SET deleted_at = ? WHERE id = ?`, oldTime, docOld.ID); err != nil {
		t.Fatalf("backdate old: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `UPDATE documents SET deleted_at = ? WHERE id = ?`, freshTime, docFresh.ID); err != nil {
		t.Fatalf("backdate fresh: %v", err)
	}
	purged, err := docs.PurgeExpired(ctx)
	if err != nil {
		t.Fatalf("purge expired: %v", err)
	}
	if purged != 1 {
		t.Fatalf("expected 1 purged doc, got %d", purged)
	}
	trash, err = docs.ListTrash(ctx, alice.User.ID, wsID)
	if err != nil || len(trash) != 1 || trash[0].ID != docFresh.ID {
		t.Fatalf("expected only docFresh left in trash, got %+v (err=%v)", trash, err)
	}
}
