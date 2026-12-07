package mcp_test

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
	"kibinotes/internal/mcp"
	"kibinotes/internal/workspaces"
)

func setupMCP(t *testing.T) (*mcp.Server, *auth.Service, *workspaces.Repository, *documents.Repository, *apikeys.Repository) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	authSvc := auth.NewService(conn)
	wsRepo := workspaces.NewRepository(conn)
	docRepo := documents.NewRepository(conn)
	keyRepo := apikeys.NewRepository(conn)
	return mcp.NewServer(keyRepo, wsRepo, docRepo), authSvc, wsRepo, docRepo, keyRepo
}

func postMCP(t *testing.T, handler http.Handler, token string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal rpc: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestMCPAuthAndTransport(t *testing.T) {
	srv, authSvc, _, _, keyRepo := setupMCP(t)
	ctx := context.Background()

	alice, err := authSvc.Signup(ctx, "alice", "password123")
	if err != nil {
		t.Fatalf("signup: %v", err)
	}
	apiOnly, err := keyRepo.Create(ctx, alice.User.ID, apikeys.CreateInput{
		Name:          "API only",
		AllowAPI:      true,
		AllowMCP:      false,
		Permission:    apikeys.PermissionWrite,
		AllWorkspaces: true,
	})
	if err != nil {
		t.Fatalf("create api-only key: %v", err)
	}

	// Missing auth -> 401
	rec := postMCP(t, srv, "", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// API-only key -> 403
	rec = postMCP(t, srv, apiOnly.Secret, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for API-only key on /mcp, got %d", rec.Code)
	}

	// GET /mcp -> 405, DELETE /mcp -> 204
	getRec := httptest.NewRecorder()
	srv.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/mcp", nil))
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET /mcp, got %d", getRec.Code)
	}
	delRec := httptest.NewRecorder()
	srv.ServeHTTP(delRec, httptest.NewRequest(http.MethodDelete, "/mcp", nil))
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for DELETE /mcp, got %d", delRec.Code)
	}
}

func TestMCPScopesAndBlockMutationFlow(t *testing.T) {
	srv, authSvc, wsRepo, _, keyRepo := setupMCP(t)
	ctx := context.Background()

	alice, err := authSvc.Signup(ctx, "alice", "password123")
	if err != nil {
		t.Fatalf("signup: %v", err)
	}
	wsWork, err := wsRepo.Create(ctx, alice.User.ID, "Work")
	if err != nil {
		t.Fatalf("create Work ws: %v", err)
	}

	readOnlyScoped, err := keyRepo.Create(ctx, alice.User.ID, apikeys.CreateInput{
		Name:         "Read Work MCP",
		AllowMCP:     true,
		Permission:   apikeys.PermissionRead,
		WorkspaceIDs: []string{wsWork.ID},
	})
	if err != nil {
		t.Fatalf("create readonly key: %v", err)
	}

	writeAll, err := keyRepo.Create(ctx, alice.User.ID, apikeys.CreateInput{
		Name:          "Write All MCP",
		AllowMCP:      true,
		Permission:    apikeys.PermissionWrite,
		AllWorkspaces: true,
	})
	if err != nil {
		t.Fatalf("create writeAll key: %v", err)
	}

	// Future workspace created AFTER writeAll key.
	wsFuture, err := wsRepo.Create(ctx, alice.User.ID, "Future")
	if err != nil {
		t.Fatalf("create Future ws: %v", err)
	}

	// Initialize + notification
	rec := postMCP(t, srv, writeAll.Secret, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params":  map[string]any{"protocolVersion": "2025-03-26"},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kibinotes"`) {
		t.Fatalf("unexpected initialize response: %d %s", rec.Code, rec.Body.String())
	}

	notifRec := postMCP(t, srv, writeAll.Secret, map[string]any{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	})
	if notifRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for notification, got %d", notifRec.Code)
	}

	// Read schema resource
	resRec := postMCP(t, srv, readOnlyScoped.Secret, map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "resources/read",
		"params":  map[string]any{"uri": "kibinotes://schema/blocks"},
	})
	if resRec.Code != http.StatusOK || !strings.Contains(resRec.Body.String(), "pageLink") {
		t.Fatalf("expected schema resource with pageLink, got %d %s", resRec.Code, resRec.Body.String())
	}

	// Read-only key tools/list hides write tools
	toolsRec := postMCP(t, srv, readOnlyScoped.Secret, map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/list",
	})
	if strings.Contains(toolsRec.Body.String(), `"mutate_blocks"`) {
		t.Fatalf("read-only key should not list write tools: %s", toolsRec.Body.String())
	}

	// Read-only key cannot invoke create_document
	deniedRec := postMCP(t, srv, readOnlyScoped.Secret, map[string]any{
		"jsonrpc": "2.0",
		"id":      4,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "create_document",
			"arguments": map[string]any{
				"workspaceId": wsWork.ID,
				"parentId":    wsWork.RootDocumentID,
				"title":       "Blocked",
			},
		},
	})
	if !strings.Contains(deniedRec.Body.String(), `"isError":true`) || !strings.Contains(deniedRec.Body.String(), "read-only") {
		t.Fatalf("expected read-only tool error, got %s", deniedRec.Body.String())
	}

	// Scoped key list_workspaces returns ONLY wsWork, and cannot read default workspace
	wsListRec := postMCP(t, srv, readOnlyScoped.Secret, map[string]any{
		"jsonrpc": "2.0",
		"id":      5,
		"method":  "tools/call",
		"params":  map[string]any{"name": "list_workspaces", "arguments": map[string]any{}},
	})
	if !strings.Contains(wsListRec.Body.String(), wsWork.ID) || strings.Contains(wsListRec.Body.String(), wsFuture.ID) {
		t.Fatalf("expected only Work workspace in scoped list, got %s", wsListRec.Body.String())
	}

	// All-workspaces write key can create & mutate a doc in wsFuture (created after key!)
	createRec := postMCP(t, srv, writeAll.Secret, map[string]any{
		"jsonrpc": "2.0",
		"id":      6,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "create_document",
			"arguments": map[string]any{
				"workspaceId": wsFuture.ID,
				"parentId":    wsFuture.RootDocumentID,
				"title":       "Cluster Runbook",
				"blocks": []map[string]any{
					{
						"id":      "blk-1",
						"type":    "paragraph",
						"content": []map[string]any{{"type": "text", "text": "Initial kubernetes notes"}},
					},
				},
			},
		},
	})
	var rpcResp struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &rpcResp); err != nil || rpcResp.Result.IsError {
		t.Fatalf("create_document failed: err=%v body=%s", err, createRec.Body.String())
	}
	var createdDoc struct {
		ID     string           `json:"id"`
		Blocks []map[string]any `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(rpcResp.Result.Content[0].Text), &createdDoc); err != nil || createdDoc.ID == "" {
		t.Fatalf("parse created doc: err=%v text=%s", err, rpcResp.Result.Content[0].Text)
	}

	// Surgical append via mutate_blocks
	mutateRec := postMCP(t, srv, writeAll.Secret, map[string]any{
		"jsonrpc": "2.0",
		"id":      7,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "mutate_blocks",
			"arguments": map[string]any{
				"workspaceId": wsFuture.ID,
				"documentId":  createdDoc.ID,
				"action":      "append",
				"blocks": []map[string]any{
					{
						"type":    "paragraph",
						"content": []map[string]any{{"type": "text", "text": "Prometheus alertmanager config"}},
					},
				},
			},
		},
	})
	if !strings.Contains(mutateRec.Body.String(), "Prometheus alertmanager config") || !strings.Contains(mutateRec.Body.String(), `"isError":false`) {
		t.Fatalf("mutate_blocks failed: %s", mutateRec.Body.String())
	}

	// FTS search should automatically find the appended block text!
	searchRec := postMCP(t, srv, writeAll.Secret, map[string]any{
		"jsonrpc": "2.0",
		"id":      8,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "search_documents",
			"arguments": map[string]any{
				"workspaceId": wsFuture.ID,
				"query":       "alertmanager",
			},
		},
	})
	if !strings.Contains(searchRec.Body.String(), createdDoc.ID) {
		t.Fatalf("expected search to find auto-indexed appended block, got %s", searchRec.Body.String())
	}
}
