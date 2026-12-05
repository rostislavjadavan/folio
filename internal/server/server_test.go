package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"folio/internal/auth"
	"folio/internal/db"
	"folio/internal/documents"
	"folio/internal/server"
	"folio/internal/workspaces"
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
		"title":       "Folio Launch Plan",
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
