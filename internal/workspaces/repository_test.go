package workspaces_test

import (
	"context"
	"errors"
	"testing"

	"kibinotes/internal/auth"
	"kibinotes/internal/db"
	"kibinotes/internal/workspaces"
)

func TestWorkspaceLifecycleAndIsolation(t *testing.T) {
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
	repo := workspaces.NewRepository(conn)

	alice, err := authSvc.Signup(ctx, "alice", "password123")
	if err != nil {
		t.Fatalf("signup alice: %v", err)
	}
	bob, err := authSvc.Signup(ctx, "bob", "password123")
	if err != nil {
		t.Fatalf("signup bob: %v", err)
	}

	// Alice cannot delete her last workspace.
	if err := repo.Delete(ctx, alice.User.ID, alice.DefaultWorkspaceID); !errors.Is(err, workspaces.ErrLastWorkspace) {
		t.Fatalf("expected ErrLastWorkspace, got %v", err)
	}

	// Create second workspace with root doc.
	work, err := repo.Create(ctx, alice.User.ID, "Work")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if work.RootDocumentID == "" {
		t.Fatal("expected root document id")
	}

	// Bob cannot rename or delete Alice's workspace.
	if _, err := repo.Rename(ctx, bob.User.ID, work.ID, "Hacked"); !errors.Is(err, workspaces.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-user rename, got %v", err)
	}
	if err := repo.Delete(ctx, bob.User.ID, work.ID); !errors.Is(err, workspaces.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-user delete, got %v", err)
	}

	// Alice updates name, icon, and color, and invalid values are rejected.
	renamed, err := repo.Rename(ctx, alice.User.ID, work.ID, "Engineering")
	if err != nil {
		t.Fatalf("rename workspace: %v", err)
	}
	if renamed.Name != "Engineering" {
		t.Fatalf("expected Engineering, got %q", renamed.Name)
	}

	icon := "fluent:rocket"
	color := "blue"
	styled, err := repo.Update(ctx, alice.User.ID, work.ID, workspaces.UpdateInput{
		Icon:  &icon,
		Color: &color,
	})
	if err != nil {
		t.Fatalf("update workspace appearance: %v", err)
	}
	if styled.Icon != "fluent:rocket" || styled.Color != "blue" {
		t.Fatalf("expected icon=fluent:rocket color=blue, got icon=%q color=%q", styled.Icon, styled.Color)
	}

	badColor := "neon-rainbow"
	if _, err := repo.Update(ctx, alice.User.ID, work.ID, workspaces.UpdateInput{Color: &badColor}); !errors.Is(err, workspaces.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for invalid color, got %v", err)
	}

	list, err := repo.List(ctx, alice.User.ID)
	if err != nil || len(list) != 2 {
		t.Fatalf("expected 2 workspaces, got %d (err=%v)", len(list), err)
	}

	if err := repo.Delete(ctx, alice.User.ID, work.ID); err != nil {
		t.Fatalf("delete workspace: %v", err)
	}

	list, err = repo.List(ctx, alice.User.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 workspace after delete, got %d (err=%v)", len(list), err)
	}
}
