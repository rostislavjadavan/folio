package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kibinotes/internal/apikeys"
	"kibinotes/internal/auth"
	"kibinotes/internal/db"
	"kibinotes/internal/documents"
	"kibinotes/internal/server"
	"kibinotes/internal/workspaces"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app := server.New(
		auth.NewService(conn),
		workspaces.NewRepository(conn),
		documents.NewRepository(conn),
		apikeys.NewRepository(conn),
		server.Options{},
	)
	return app.Handler()
}

func doJSON(t *testing.T, handler http.Handler, method, path string, body any, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, ck := range cookies {
		req.AddCookie(ck)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestAPIFullFlowAndAuthBoundaries(t *testing.T) {
	h := newTestServer(t)

	// Health endpoint is public.
	rec := doJSON(t, h, http.MethodGet, "/api/health", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on health, got %d", rec.Code)
	}

	// Auth config is public and reports allowSignup: true by default.
	rec = doJSON(t, h, http.MethodGet, "/api/auth/config", nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"allowSignup":true`) {
		t.Fatalf("expected allowSignup=true by default, got %d %s", rec.Code, rec.Body.String())
	}

	// Protected routes reject unauthenticated calls.
	rec = doJSON(t, h, http.MethodGet, "/api/workspaces", nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without cookie, got %d", rec.Code)
	}

	// Alice signs up.
	rec = doJSON(t, h, http.MethodPost, "/api/auth/signup", map[string]string{
		"username": "alice",
		"password": "password123",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on signup, got %d: %s", rec.Code, rec.Body.String())
	}
	aliceCookies := rec.Result().Cookies()
	if len(aliceCookies) == 0 {
		t.Fatal("expected session cookie on signup")
	}
	var signupResp struct {
		User               auth.User `json:"user"`
		DefaultWorkspaceID string    `json:"defaultWorkspaceId"`
		DefaultDocumentID  string    `json:"defaultDocumentId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &signupResp); err != nil {
		t.Fatalf("decode signup: %v", err)
	}

	// Bob signs up.
	rec = doJSON(t, h, http.MethodPost, "/api/auth/signup", map[string]string{
		"username": "bob",
		"password": "password123",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on bob signup, got %d", rec.Code)
	}
	bobCookies := rec.Result().Cookies()

	// Bob cannot access Alice's workspace documents.
	rec = doJSON(t, h, http.MethodGet, "/api/workspaces/"+signupResp.DefaultWorkspaceID+"/documents", nil, bobCookies)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when bob accesses alice workspace, got %d", rec.Code)
	}

	// Alice cannot delete her last workspace.
	rec = doJSON(t, h, http.MethodDelete, "/api/workspaces/"+signupResp.DefaultWorkspaceID, nil, aliceCookies)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 deleting last workspace, got %d", rec.Code)
	}

	// Alice creates a child document under root.
	rec = doJSON(t, h, http.MethodPost, "/api/workspaces/"+signupResp.DefaultWorkspaceID+"/documents", map[string]string{
		"parentId": signupResp.DefaultDocumentID,
		"title":    "Project Plan",
	}, aliceCookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating doc, got %d: %s", rec.Code, rec.Body.String())
	}
	var docA documents.Document
	_ = json.Unmarshal(rec.Body.Bytes(), &docA)

	// Alice cannot delete root document.
	rec = doJSON(t, h, http.MethodDelete, "/api/workspaces/"+signupResp.DefaultWorkspaceID+"/documents/"+signupResp.DefaultDocumentID, nil, aliceCookies)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 deleting root doc, got %d", rec.Code)
	}

	// Alice updates docA and searches for it.
	rec = doJSON(t, h, http.MethodPatch, "/api/workspaces/"+signupResp.DefaultWorkspaceID+"/documents/"+docA.ID, map[string]string{
		"title":       "kibinotes Launch Plan",
		"contentJson": `[{"type":"paragraph","content":[{"type":"text","text":"Ship v1"}]}]`,
		"contentText": "Ship v1 with BlockNote editor",
	}, aliceCookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 updating doc, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, http.MethodGet, "/api/workspaces/"+signupResp.DefaultWorkspaceID+"/search?q=BlockNote", nil, aliceCookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on search, got %d: %s", rec.Code, rec.Body.String())
	}
	var searchResp struct {
		Results []documents.SearchResult `json:"results"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &searchResp)
	if len(searchResp.Results) != 1 || searchResp.Results[0].ID != docA.ID {
		t.Fatalf("expected docA in search results, got %+v", searchResp.Results)
	}

	// Alice moves docA to Trash -> shows in /trash, restore brings it back, then trash + empty removes it.
	rec = doJSON(t, h, http.MethodDelete, "/api/workspaces/"+signupResp.DefaultWorkspaceID+"/documents/"+docA.ID, nil, aliceCookies)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 trashing docA, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/workspaces/"+signupResp.DefaultWorkspaceID+"/trash", nil, aliceCookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 listing trash, got %d", rec.Code)
	}
	var trashResp struct {
		Documents []documents.TrashItem `json:"documents"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &trashResp)
	if len(trashResp.Documents) != 1 || trashResp.Documents[0].ID != docA.ID {
		t.Fatalf("expected docA in trash, got %+v", trashResp.Documents)
	}
	// Bob cannot view Alice's trash.
	rec = doJSON(t, h, http.MethodGet, "/api/workspaces/"+signupResp.DefaultWorkspaceID+"/trash", nil, bobCookies)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when bob accesses alice trash, got %d", rec.Code)
	}
	// Alice restores docA.
	rec = doJSON(t, h, http.MethodPost, "/api/workspaces/"+signupResp.DefaultWorkspaceID+"/trash/"+docA.ID+"/restore", nil, aliceCookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 restoring docA, got %d: %s", rec.Code, rec.Body.String())
	}
	// Trash again and empty trash.
	rec = doJSON(t, h, http.MethodDelete, "/api/workspaces/"+signupResp.DefaultWorkspaceID+"/documents/"+docA.ID, nil, aliceCookies)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 re-trashing docA, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodDelete, "/api/workspaces/"+signupResp.DefaultWorkspaceID+"/trash", nil, aliceCookies)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 emptying trash, got %d", rec.Code)
	}

	// Alice logs out -> /api/auth/me returns 401.
	rec = doJSON(t, h, http.MethodPost, "/api/auth/logout", nil, aliceCookies)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on logout, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/auth/me", nil, aliceCookies)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", rec.Code)
	}

	// Bob deletes everything -> /api/auth/me returns 401 and login fails.
	rec = doJSON(t, h, http.MethodDelete, "/api/auth/me", nil, bobCookies)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on account delete, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/auth/me", nil, bobCookies)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after account delete, got %d", rec.Code)
	}
}

func doBearerJSON(t *testing.T, handler http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestAPIKeysRESTAndMCPIntegration(t *testing.T) {
	h := newTestServer(t)

	// Signup Alice and create a second workspace "Homelab".
	rec := doJSON(t, h, http.MethodPost, "/api/auth/signup", map[string]string{
		"username": "alice",
		"password": "password123",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup: %d %s", rec.Code, rec.Body.String())
	}
	aliceCookies := rec.Result().Cookies()
	var signupResp struct {
		DefaultWorkspaceID string `json:"defaultWorkspaceId"`
		DefaultDocumentID  string `json:"defaultDocumentId"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &signupResp)

	rec = doJSON(t, h, http.MethodPost, "/api/workspaces", map[string]string{"name": "Homelab"}, aliceCookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create Homelab: %d %s", rec.Code, rec.Body.String())
	}
	var homelab workspaces.Workspace
	_ = json.Unmarshal(rec.Body.Bytes(), &homelab)

	// 1. Create a read-only API key scoped ONLY to Homelab.
	rec = doJSON(t, h, http.MethodPost, "/api/keys", map[string]any{
		"name":          "Homelab Reader",
		"allowApi":      true,
		"allowMcp":      false,
		"permission":    "read",
		"allWorkspaces": false,
		"workspaceIds":  []string{homelab.ID},
	}, aliceCookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create reader key: %d %s", rec.Code, rec.Body.String())
	}
	var readerKey apikeys.CreateResult
	_ = json.Unmarshal(rec.Body.Bytes(), &readerKey)

	// 2. Create an MCP-only key.
	rec = doJSON(t, h, http.MethodPost, "/api/keys", map[string]any{
		"name":          "MCP Only",
		"allowApi":      false,
		"allowMcp":      true,
		"permission":    "read",
		"allWorkspaces": true,
	}, aliceCookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create mcp-only key: %d %s", rec.Code, rec.Body.String())
	}
	var mcpOnlyKey apikeys.CreateResult
	_ = json.Unmarshal(rec.Body.Bytes(), &mcpOnlyKey)

	// 3. Create an API+MCP write key with allWorkspaces = true.
	rec = doJSON(t, h, http.MethodPost, "/api/keys", map[string]any{
		"name":          "Full Automation",
		"allowApi":      true,
		"allowMcp":      true,
		"permission":    "write",
		"allWorkspaces": true,
	}, aliceCookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create full key: %d %s", rec.Code, rec.Body.String())
	}
	var fullKey apikeys.CreateResult
	_ = json.Unmarshal(rec.Body.Bytes(), &fullKey)

	// MCP-only key cannot access REST /api/* (403).
	rec = doBearerJSON(t, h, http.MethodGet, "/api/workspaces", mcpOnlyKey.Secret, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for MCP-only key on /api/workspaces, got %d", rec.Code)
	}

	// API-only key cannot access /mcp (403).
	rec = doBearerJSON(t, h, http.MethodPost, "/mcp", readerKey.Secret, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "ping",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for API-only key on /mcp, got %d", rec.Code)
	}

	// Reader key sees only Homelab in GET /api/workspaces, gets 403 on Personal workspace, and 403 on writes.
	rec = doBearerJSON(t, h, http.MethodGet, "/api/workspaces", readerKey.Secret, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), homelab.ID) || strings.Contains(rec.Body.String(), signupResp.DefaultWorkspaceID) {
		t.Fatalf("unexpected scoped workspace list: %d %s", rec.Code, rec.Body.String())
	}
	rec = doBearerJSON(t, h, http.MethodGet, "/api/workspaces/"+signupResp.DefaultWorkspaceID+"/documents", readerKey.Secret, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 accessing unscoped workspace, got %d", rec.Code)
	}
	rec = doBearerJSON(t, h, http.MethodPost, "/api/workspaces/"+homelab.ID+"/documents", readerKey.Secret, map[string]any{
		"parentId": homelab.RootDocumentID, "title": "Blocked",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on read-only key write, got %d", rec.Code)
	}

	// Even full write key cannot manage keys or delete account (session-only -> 403).
	rec = doBearerJSON(t, h, http.MethodGet, "/api/keys", fullKey.Secret, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Bearer token on /api/keys, got %d", rec.Code)
	}
	rec = doBearerJSON(t, h, http.MethodDelete, "/api/auth/me", fullKey.Secret, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Bearer token on DELETE /api/auth/me, got %d", rec.Code)
	}

	// Schema endpoint works with Bearer token.
	rec = doBearerJSON(t, h, http.MethodGet, "/api/schema/blocks", readerKey.Secret, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "pageLink") {
		t.Fatalf("expected block schema, got %d %s", rec.Code, rec.Body.String())
	}

	// Full key creates a future workspace, creates a doc with blocks, mutates a block, and queries via /mcp!
	rec = doBearerJSON(t, h, http.MethodPost, "/api/workspaces", fullKey.Secret, map[string]string{"name": "FutureOps"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating future workspace with allWorkspaces key, got %d: %s", rec.Code, rec.Body.String())
	}
	var futureWS workspaces.Workspace
	_ = json.Unmarshal(rec.Body.Bytes(), &futureWS)

	rec = doBearerJSON(t, h, http.MethodPost, "/api/workspaces/"+futureWS.ID+"/documents", fullKey.Secret, map[string]any{
		"parentId": futureWS.RootDocumentID,
		"title":    "API Created Page",
		"blocks": []map[string]any{
			{"id": "b1", "type": "paragraph", "content": []map[string]any{{"type": "text", "text": "Hello from REST API"}}},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create doc with blocks: %d %s", rec.Code, rec.Body.String())
	}
	var createdDoc documents.Document
	_ = json.Unmarshal(rec.Body.Bytes(), &createdDoc)
	if !strings.Contains(createdDoc.ContentText, "Hello from REST API") {
		t.Fatalf("expected auto-extracted contentText, got %q", createdDoc.ContentText)
	}

	// Mutate blocks via REST POST /blocks
	rec = doBearerJSON(t, h, http.MethodPost, "/api/workspaces/"+futureWS.ID+"/documents/"+createdDoc.ID+"/blocks", fullKey.Secret, map[string]any{
		"action": "append",
		"blocks": []map[string]any{
			{"type": "paragraph", "content": []map[string]any{{"type": "text", "text": "Tailscale mesh routing"}}},
		},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Tailscale mesh routing") {
		t.Fatalf("mutate blocks: %d %s", rec.Code, rec.Body.String())
	}

	// Verify /mcp can search the newly created doc in the future workspace!
	rec = doBearerJSON(t, h, http.MethodPost, "/mcp", fullKey.Secret, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "search_documents",
			"arguments": map[string]any{
				"workspaceId": futureWS.ID,
				"query":       "Tailscale",
			},
		},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), createdDoc.ID) {
		t.Fatalf("expected MCP search to find doc, got %d %s", rec.Code, rec.Body.String())
	}

	// Revoke fullKey via session cookie -> Bearer token immediately returns 401.
	rec = doJSON(t, h, http.MethodDelete, "/api/keys/"+fullKey.Key.ID, nil, aliceCookies)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 revoking key, got %d", rec.Code)
	}
	rec = doBearerJSON(t, h, http.MethodGet, "/api/workspaces", fullKey.Secret, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after key revocation, got %d", rec.Code)
	}
}

func TestDisableSignupBlocksRegistrationButAllowsLogin(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	authSvc := auth.NewService(conn)
	if _, err := authSvc.Signup(context.Background(), "owner", "password123"); err != nil {
		t.Fatalf("seed owner: %v", err)
	}

	h := server.New(
		authSvc,
		workspaces.NewRepository(conn),
		documents.NewRepository(conn),
		apikeys.NewRepository(conn),
		server.Options{DisableSignup: true},
	).Handler()

	// Auth config reports allowSignup: false.
	rec := doJSON(t, h, http.MethodGet, "/api/auth/config", nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"allowSignup":false`) {
		t.Fatalf("expected allowSignup=false, got %d %s", rec.Code, rec.Body.String())
	}

	// Signup is rejected with 403.
	rec = doJSON(t, h, http.MethodPost, "/api/auth/signup", map[string]string{
		"username": "stranger",
		"password": "password123",
	}, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when signup disabled, got %d %s", rec.Code, rec.Body.String())
	}

	// Existing account login still succeeds.
	rec = doJSON(t, h, http.MethodPost, "/api/auth/login", map[string]string{
		"username": "owner",
		"password": "password123",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on existing user login, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestUpdatePasswordAPI(t *testing.T) {
	h := newTestServer(t)

	// Unauthenticated request fails with 401.
	rec := doJSON(t, h, http.MethodPatch, "/api/auth/password", map[string]string{
		"currentPassword": "password123",
		"newPassword":     "newpassword456",
	}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", rec.Code)
	}

	// Sign up Alice and also log in from a second browser session.
	rec = doJSON(t, h, http.MethodPost, "/api/auth/signup", map[string]string{
		"username": "alice",
		"password": "password123",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup: %d %s", rec.Code, rec.Body.String())
	}
	sessionA := rec.Result().Cookies()

	rec = doJSON(t, h, http.MethodPost, "/api/auth/login", map[string]string{
		"username": "alice",
		"password": "password123",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("second login: %d %s", rec.Code, rec.Body.String())
	}
	sessionB := rec.Result().Cookies()

	// Create a Bearer API key and verify it is blocked from changing password (403).
	rec = doJSON(t, h, http.MethodPost, "/api/keys", map[string]any{
		"name":          "cli",
		"allowApi":      true,
		"allowMcp":      false,
		"permission":    "write",
		"allWorkspaces": true,
	}, sessionA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create key: %d %s", rec.Code, rec.Body.String())
	}
	var keyResp struct {
		Secret string `json:"secret"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &keyResp)

	rec = doBearerJSON(t, h, http.MethodPatch, "/api/auth/password", keyResp.Secret, map[string]string{
		"currentPassword": "password123",
		"newPassword":     "newpassword456",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for bearer key on password update, got %d %s", rec.Code, rec.Body.String())
	}

	// Wrong current password -> 400.
	rec = doJSON(t, h, http.MethodPatch, "/api/auth/password", map[string]string{
		"currentPassword": "wrongpassword",
		"newPassword":     "newpassword456",
	}, sessionA)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for wrong current password, got %d %s", rec.Code, rec.Body.String())
	}

	// Invalid new password -> 400.
	rec = doJSON(t, h, http.MethodPatch, "/api/auth/password", map[string]string{
		"currentPassword": "password123",
		"newPassword":     "short",
	}, sessionA)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for short new password, got %d %s", rec.Code, rec.Body.String())
	}

	// Unchanged password -> 400.
	rec = doJSON(t, h, http.MethodPatch, "/api/auth/password", map[string]string{
		"currentPassword": "password123",
		"newPassword":     "password123",
	}, sessionA)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unchanged password, got %d %s", rec.Code, rec.Body.String())
	}

	// Valid password change -> 204 + rotated session cookie.
	rec = doJSON(t, h, http.MethodPatch, "/api/auth/password", map[string]string{
		"currentPassword": "password123",
		"newPassword":     "newpassword456",
	}, sessionA)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 updating password, got %d %s", rec.Code, rec.Body.String())
	}
	rotatedCookies := rec.Result().Cookies()
	if len(rotatedCookies) == 0 {
		t.Fatal("expected rotated session cookie after password update")
	}

	// Old sessions A and B are both revoked; rotated session stays valid.
	rec = doJSON(t, h, http.MethodGet, "/api/auth/me", nil, sessionA)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old sessionA invalidated, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/auth/me", nil, sessionB)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected other sessionB invalidated, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/auth/me", nil, rotatedCookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected rotated session valid, got %d %s", rec.Code, rec.Body.String())
	}

	// Old password cannot log in; new password can.
	rec = doJSON(t, h, http.MethodPost, "/api/auth/login", map[string]string{
		"username": "alice",
		"password": "password123",
	}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old password rejected on login, got %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodPost, "/api/auth/login", map[string]string{
		"username": "alice",
		"password": "newpassword456",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected new password accepted on login, got %d %s", rec.Code, rec.Body.String())
	}
}
