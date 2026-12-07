package apikeys_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"kibinotes/internal/apikeys"
	"kibinotes/internal/auth"
	"kibinotes/internal/db"
	"kibinotes/internal/workspaces"
)

func setupRepos(t *testing.T) (*auth.Service, *workspaces.Repository, *apikeys.Repository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return auth.NewService(conn), workspaces.NewRepository(conn), apikeys.NewRepository(conn)
}

func TestAPIKeyLifecycleAndScoping(t *testing.T) {
	authSvc, wsRepo, keyRepo := setupRepos(t)
	ctx := context.Background()

	alice, err := authSvc.Signup(ctx, "alice", "password123")
	if err != nil {
		t.Fatalf("signup alice: %v", err)
	}
	bob, err := authSvc.Signup(ctx, "bob", "password123")
	if err != nil {
		t.Fatalf("signup bob: %v", err)
	}

	ws2, err := wsRepo.Create(ctx, alice.User.ID, "Work")
	if err != nil {
		t.Fatalf("create ws2: %v", err)
	}

	// Reject key with neither API nor MCP.
	if _, err := keyRepo.Create(ctx, alice.User.ID, apikeys.CreateInput{
		Name:          "Invalid",
		Permission:    apikeys.PermissionRead,
		AllWorkspaces: true,
	}); !errors.Is(err, apikeys.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput when both scopes false, got %v", err)
	}

	// Reject selecting another user's workspace.
	if _, err := keyRepo.Create(ctx, alice.User.ID, apikeys.CreateInput{
		Name:         "Cross-user",
		AllowAPI:     true,
		Permission:   apikeys.PermissionRead,
		WorkspaceIDs: []string{bob.DefaultWorkspaceID},
	}); !errors.Is(err, apikeys.ErrInvalidWorkspace) {
		t.Fatalf("expected ErrInvalidWorkspace for bob's workspace, got %v", err)
	}

	// Create workspace-scoped read-only MCP key.
	scopedRes, err := keyRepo.Create(ctx, alice.User.ID, apikeys.CreateInput{
		Name:         "MCP Work Reader",
		AllowMCP:     true,
		Permission:   apikeys.PermissionRead,
		WorkspaceIDs: []string{ws2.ID, ws2.ID}, // duplicate should be deduped
	})
	if err != nil {
		t.Fatalf("create scoped key: %v", err)
	}
	if !strings.HasPrefix(scopedRes.Secret, "kbn_") {
		t.Fatalf("expected kbn_ prefix, got %q", scopedRes.Secret)
	}
	if len(scopedRes.Key.WorkspaceIDs) != 1 || scopedRes.Key.WorkspaceIDs[0] != ws2.ID {
		t.Fatalf("expected deduped workspaceIds [%s], got %v", ws2.ID, scopedRes.Key.WorkspaceIDs)
	}

	// Create all-workspaces read-write API+MCP key.
	allRes, err := keyRepo.Create(ctx, alice.User.ID, apikeys.CreateInput{
		Name:          "Full Access",
		AllowAPI:      true,
		AllowMCP:      true,
		Permission:    apikeys.PermissionWrite,
		AllWorkspaces: true,
	})
	if err != nil {
		t.Fatalf("create all-workspaces key: %v", err)
	}

	// Authenticate scoped key.
	authCtx, err := keyRepo.Authenticate(ctx, scopedRes.Secret)
	if err != nil {
		t.Fatalf("authenticate scoped key: %v", err)
	}
	if authCtx.User.ID != alice.User.ID {
		t.Fatalf("unexpected user id %s", authCtx.User.ID)
	}
	if authCtx.Key.AllowAPI || !authCtx.Key.AllowMCP || authCtx.Key.CanWrite() {
		t.Fatalf("unexpected key capabilities: %+v", authCtx.Key)
	}
	if !authCtx.Key.CanAccessWorkspace(ws2.ID) || authCtx.Key.CanAccessWorkspace(alice.DefaultWorkspaceID) {
		t.Fatalf("unexpected workspace access for scoped key: %+v", authCtx.Key)
	}
	if authCtx.Key.LastUsedAt == nil {
		t.Fatal("expected lastUsedAt to be set on authenticate")
	}

	// Future workspace created AFTER all-workspaces key is automatically accessible.
	ws3, err := wsRepo.Create(ctx, alice.User.ID, "Future")
	if err != nil {
		t.Fatalf("create ws3: %v", err)
	}
	allAuth, err := keyRepo.Authenticate(ctx, allRes.Secret)
	if err != nil {
		t.Fatalf("authenticate all key: %v", err)
	}
	if !allAuth.Key.CanAccessWorkspace(ws3.ID) {
		t.Fatal("expected all-workspaces key to include newly created workspace")
	}

	// Bob cannot delete Alice's key.
	if err := keyRepo.Delete(ctx, bob.User.ID, scopedRes.Key.ID); !errors.Is(err, apikeys.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-user delete, got %v", err)
	}

	// List returns both keys for Alice.
	listed, err := keyRepo.List(ctx, alice.User.ID)
	if err != nil || len(listed) != 2 {
		t.Fatalf("expected 2 keys, got err=%v len=%d", err, len(listed))
	}

	// Deleting key immediately revokes auth.
	if err := keyRepo.Delete(ctx, alice.User.ID, scopedRes.Key.ID); err != nil {
		t.Fatalf("delete key: %v", err)
	}
	if _, err := keyRepo.Authenticate(ctx, scopedRes.Secret); !errors.Is(err, apikeys.ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey after revoke, got %v", err)
	}
}
