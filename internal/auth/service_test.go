package auth_test

import (
	"context"
	"errors"
	"testing"

	"kibinotes/internal/auth"
	"kibinotes/internal/db"
)

func setupAuthDB(t *testing.T) *auth.Service {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return auth.NewService(conn)
}

func TestSignupLoginAuthenticateLogout(t *testing.T) {
	ctx := context.Background()
	svc := setupAuthDB(t)

	res, err := svc.Signup(ctx, "Alice_01", "supersecret123")
	if err != nil {
		t.Fatalf("signup: %v", err)
	}
	if res.User.Username != "Alice_01" {
		t.Fatalf("unexpected username: %q", res.User.Username)
	}
	if res.DefaultWorkspaceID == "" || res.DefaultDocumentID == "" || res.SessionToken == "" {
		t.Fatal("expected default workspace, root document, and session token")
	}

	// Duplicate username (case-insensitive) fails.
	if _, err := svc.Signup(ctx, "alice_01", "anothersecret"); !errors.Is(err, auth.ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}

	// Invalid username/password rejected.
	if _, err := svc.Signup(ctx, "ab", "validpass123"); !errors.Is(err, auth.ErrInvalidUsername) {
		t.Fatalf("expected ErrInvalidUsername, got %v", err)
	}
	if _, err := svc.Signup(ctx, "validuser", "short"); !errors.Is(err, auth.ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword, got %v", err)
	}

	// Authenticate with signup token.
	user, err := svc.Authenticate(ctx, res.SessionToken)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if user.ID != res.User.ID {
		t.Fatalf("expected user %s, got %s", res.User.ID, user.ID)
	}

	// Login with wrong password fails.
	if _, err := svc.Login(ctx, "alice_01", "wrongpass"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}

	// Login with case-insensitive username succeeds.
	loginRes, err := svc.Login(ctx, "alice_01", "supersecret123")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if loginRes.User.ID != res.User.ID {
		t.Fatalf("expected same user id")
	}

	// Logout invalidates session.
	if err := svc.Logout(ctx, loginRes.SessionToken); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := svc.Authenticate(ctx, loginRes.SessionToken); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated after logout, got %v", err)
	}

	// DeleteAccount removes user, sessions, workspaces, documents, and FTS entries.
	if err := svc.DeleteAccount(ctx, res.User.ID); err != nil {
		t.Fatalf("delete account: %v", err)
	}
	if _, err := svc.Authenticate(ctx, res.SessionToken); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated after account delete, got %v", err)
	}
	if _, err := svc.Login(ctx, "alice_01", "supersecret123"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials after account delete, got %v", err)
	}
}
