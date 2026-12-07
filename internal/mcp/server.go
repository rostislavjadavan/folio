package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"kibinotes/internal/apikeys"
	"kibinotes/internal/blocks"
	"kibinotes/internal/documents"
	"kibinotes/internal/workspaces"
)

const (
	defaultProtocolVersion = "2025-03-26"
	blockSchemaURI         = "kibinotes://schema/blocks"
)

var supportedProtocolVersions = map[string]bool{
	"2025-06-18": true,
	"2025-03-26": true,
	"2024-11-05": true,
}

type Server struct {
	apiKeys    *apikeys.Repository
	workspaces *workspaces.Repository
	documents  *documents.Repository
}

func NewServer(
	apiKeysRepo *apikeys.Repository,
	workspaceRepo *workspaces.Repository,
	docRepo *documents.Repository,
) *Server {
	return &Server{
		apiKeys:    apiKeysRepo,
		workspaces: workspaceRepo,
		documents:  docRepo,
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	write       bool
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Allow", "POST, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"message": "SSE streams are not offered on GET /mcp; send JSON-RPC requests via POST /mcp",
		})
		return
	case http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodPost:
		// Continue below.
	default:
		w.Header().Set("Allow", "POST, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "method not allowed"})
		return
	}

	token, ok := extractBearerToken(r.Header.Get("Authorization"))
	if !ok {
		w.Header().Set("WWW-Authenticate", `Bearer realm="kibinotes-mcp"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "Bearer API key required"})
		return
	}

	authCtx, err := s.apiKeys.Authenticate(r.Context(), token)
	if err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer realm="kibinotes-mcp", error="invalid_token"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "invalid API key"})
		return
	}
	if !authCtx.Key.AllowMCP {
		writeJSON(w, http.StatusForbidden, map[string]string{"message": "API key is not enabled for MCP access"})
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &rpcError{Code: -32700, Message: "failed to read request body"},
		})
		return
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		writeJSON(w, http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &rpcError{Code: -32700, Message: "empty JSON-RPC request"},
		})
		return
	}

	if trimmed[0] == '[' {
		var batch []rpcRequest
		if err := json.Unmarshal(trimmed, &batch); err != nil || len(batch) == 0 {
			writeJSON(w, http.StatusBadRequest, rpcResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &rpcError{Code: -32600, Message: "invalid JSON-RPC batch request"},
			})
			return
		}
		responses := make([]rpcResponse, 0, len(batch))
		for _, req := range batch {
			if resp := s.handleRPC(r.Context(), authCtx, req); resp != nil {
				responses = append(responses, *resp)
			}
		}
		if len(responses) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeJSON(w, http.StatusOK, responses)
		return
	}

	var req rpcRequest
	if err := json.Unmarshal(trimmed, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &rpcError{Code: -32700, Message: "invalid JSON-RPC payload"},
		})
		return
	}

	resp := s.handleRPC(r.Context(), authCtx, req)
	if resp == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleRPC(ctx context.Context, authCtx apikeys.AuthContext, req rpcRequest) *rpcResponse {
	isNotification := len(bytes.TrimSpace(req.ID)) == 0

	if req.JSONRPC != "2.0" || strings.TrimSpace(req.Method) == "" {
		if isNotification {
			return nil
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32600, Message: "invalid JSON-RPC 2.0 request"},
		}
	}

	switch req.Method {
	case "notifications/initialized", "notifications/cancelled":
		return nil

	case "ping":
		if isNotification {
			return nil
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}

	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		version := defaultProtocolVersion
		if supportedProtocolVersions[params.ProtocolVersion] {
			version = params.ProtocolVersion
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": version,
				"capabilities": map[string]any{
					"tools":     map[string]any{"listChanged": false},
					"resources": map[string]any{"subscribe": false, "listChanged": false},
				},
				"serverInfo": map[string]any{
					"name":    "kibinotes",
					"version": "1.0.0",
				},
				"instructions": "kibinotes stores document content as canonical BlockNote Block[] JSON arrays so built-in blocks and custom elements (such as pageLink pills) are preserved losslessly. Call get_block_schema (or read kibinotes://schema/blocks) before creating or editing blocks. Prefer mutate_blocks for surgical block-level edits on existing documents.",
			},
		}

	case "resources/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"resources": []map[string]any{
					{
						"uri":         blockSchemaURI,
						"name":        "kibinotes BlockNote Block[] JSON Schema",
						"description": "Canonical JSON Schema and examples for kibinotes document blocks (including pageLink inline pills and custom block support).",
						"mimeType":    "application/json",
					},
				},
			},
		}

	case "resources/read":
		var params struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || params.URI != blockSchemaURI {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "unknown resource URI"},
			}
		}
		schemaBytes, _ := json.MarshalIndent(blocks.SchemaDocument(), "", "  ")
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"contents": []map[string]any{
					{
						"uri":      blockSchemaURI,
						"mimeType": "application/json",
						"text":     string(schemaBytes),
					},
				},
			},
		}

	case "tools/list":
		allTools := toolDefinitions()
		visible := make([]toolDefinition, 0, len(allTools))
		for _, t := range allTools {
			if t.write && !authCtx.Key.CanWrite() {
				continue
			}
			visible = append(visible, t)
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": visible,
			},
		}

	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.Name) == "" {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid tools/call parameters"},
			}
		}
		result, rpcErr := s.callTool(ctx, authCtx, params.Name, params.Arguments)
		if rpcErr != nil {
			return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: rpcErr}
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result}

	default:
		if isNotification {
			return nil
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: fmt.Sprintf("method not found: %s", req.Method)},
		}
	}
}

func (s *Server) callTool(ctx context.Context, authCtx apikeys.AuthContext, name string, rawArgs json.RawMessage) (map[string]any, *rpcError) {
	if len(bytes.TrimSpace(rawArgs)) == 0 {
		rawArgs = json.RawMessage(`{}`)
	}

	switch name {
	case "get_block_schema":
		return toolJSONResult(blocks.SchemaDocument()), nil

	case "list_workspaces":
		items, err := s.workspaces.List(ctx, authCtx.User.ID)
		if err != nil {
			return toolErrorResult(err.Error()), nil
		}
		filtered := make([]workspaces.Workspace, 0, len(items))
		for _, ws := range items {
			if authCtx.Key.CanAccessWorkspace(ws.ID) {
				filtered = append(filtered, ws)
			}
		}
		return toolJSONResult(map[string]any{"workspaces": filtered}), nil

	case "list_documents":
		var args struct {
			WorkspaceID string `json:"workspaceId"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || strings.TrimSpace(args.WorkspaceID) == "" {
			return toolErrorResult("workspaceId is required"), nil
		}
		if !authCtx.Key.CanAccessWorkspace(args.WorkspaceID) {
			return toolErrorResult("API key does not have access to this workspace"), nil
		}
		items, err := s.documents.ListTree(ctx, authCtx.User.ID, args.WorkspaceID)
		if err != nil {
			return toolErrorResult(err.Error()), nil
		}
		return toolJSONResult(map[string]any{"documents": items}), nil

	case "search_documents":
		var args struct {
			WorkspaceID string `json:"workspaceId"`
			Query       string `json:"query"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || strings.TrimSpace(args.WorkspaceID) == "" {
			return toolErrorResult("workspaceId is required"), nil
		}
		if !authCtx.Key.CanAccessWorkspace(args.WorkspaceID) {
			return toolErrorResult("API key does not have access to this workspace"), nil
		}
		results, err := s.documents.Search(ctx, authCtx.User.ID, args.WorkspaceID, args.Query)
		if err != nil {
			return toolErrorResult(err.Error()), nil
		}
		return toolJSONResult(map[string]any{"results": results}), nil

	case "get_document":
		var args struct {
			WorkspaceID string `json:"workspaceId"`
			DocumentID  string `json:"documentId"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || strings.TrimSpace(args.WorkspaceID) == "" || strings.TrimSpace(args.DocumentID) == "" {
			return toolErrorResult("workspaceId and documentId are required"), nil
		}
		if !authCtx.Key.CanAccessWorkspace(args.WorkspaceID) {
			return toolErrorResult("API key does not have access to this workspace"), nil
		}
		doc, err := s.documents.Get(ctx, authCtx.User.ID, args.WorkspaceID, args.DocumentID)
		if err != nil {
			return toolErrorResult(err.Error()), nil
		}
		return toolJSONResult(formatDocumentResponse(doc)), nil

	case "list_trash":
		var args struct {
			WorkspaceID string `json:"workspaceId"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || strings.TrimSpace(args.WorkspaceID) == "" {
			return toolErrorResult("workspaceId is required"), nil
		}
		if !authCtx.Key.CanAccessWorkspace(args.WorkspaceID) {
			return toolErrorResult("API key does not have access to this workspace"), nil
		}
		items, err := s.documents.ListTrash(ctx, authCtx.User.ID, args.WorkspaceID)
		if err != nil {
			return toolErrorResult(err.Error()), nil
		}
		return toolJSONResult(map[string]any{"documents": items}), nil

	case "create_document":
		if !authCtx.Key.CanWrite() {
			return toolErrorResult("API key is read-only"), nil
		}
		var args struct {
			WorkspaceID string          `json:"workspaceId"`
			ParentID    string          `json:"parentId"`
			Title       string          `json:"title"`
			Icon        string          `json:"icon"`
			Blocks      json.RawMessage `json:"blocks"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || strings.TrimSpace(args.WorkspaceID) == "" || strings.TrimSpace(args.ParentID) == "" {
			return toolErrorResult("workspaceId and parentId are required"), nil
		}
		if !authCtx.Key.CanAccessWorkspace(args.WorkspaceID) {
			return toolErrorResult("API key does not have access to this workspace"), nil
		}
		doc, err := s.documents.CreateWithInput(ctx, authCtx.User.ID, args.WorkspaceID, documents.CreateInput{
			ParentID:    args.ParentID,
			Title:       args.Title,
			Icon:        args.Icon,
			ContentJSON: string(bytes.TrimSpace(args.Blocks)),
		})
		if err != nil {
			return toolErrorResult(err.Error()), nil
		}
		return toolJSONResult(formatDocumentResponse(doc)), nil

	case "update_document":
		if !authCtx.Key.CanWrite() {
			return toolErrorResult("API key is read-only"), nil
		}
		var args struct {
			WorkspaceID string          `json:"workspaceId"`
			DocumentID  string          `json:"documentId"`
			Title       *string         `json:"title"`
			Icon        *string         `json:"icon"`
			Blocks      json.RawMessage `json:"blocks"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || strings.TrimSpace(args.WorkspaceID) == "" || strings.TrimSpace(args.DocumentID) == "" {
			return toolErrorResult("workspaceId and documentId are required"), nil
		}
		if !authCtx.Key.CanAccessWorkspace(args.WorkspaceID) {
			return toolErrorResult("API key does not have access to this workspace"), nil
		}
		var contentJSON *string
		if trimmed := bytes.TrimSpace(args.Blocks); len(trimmed) > 0 && string(trimmed) != "null" {
			s := string(trimmed)
			contentJSON = &s
		}
		doc, err := s.documents.Update(ctx, authCtx.User.ID, args.WorkspaceID, args.DocumentID, documents.UpdateInput{
			Title:       args.Title,
			Icon:        args.Icon,
			ContentJSON: contentJSON,
		})
		if err != nil {
			return toolErrorResult(err.Error()), nil
		}
		return toolJSONResult(formatDocumentResponse(doc)), nil

	case "mutate_blocks":
		if !authCtx.Key.CanWrite() {
			return toolErrorResult("API key is read-only"), nil
		}
		var args struct {
			WorkspaceID   string          `json:"workspaceId"`
			DocumentID    string          `json:"documentId"`
			Action        string          `json:"action"`
			Blocks        json.RawMessage `json:"blocks"`
			Block         json.RawMessage `json:"block"`
			BlockID       string          `json:"blockId"`
			ParentBlockID string          `json:"parentBlockId"`
			Placement     string          `json:"placement"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || strings.TrimSpace(args.WorkspaceID) == "" || strings.TrimSpace(args.DocumentID) == "" {
			return toolErrorResult("workspaceId and documentId are required"), nil
		}
		if !authCtx.Key.CanAccessWorkspace(args.WorkspaceID) {
			return toolErrorResult("API key does not have access to this workspace"), nil
		}
		doc, err := s.documents.MutateBlocks(ctx, authCtx.User.ID, args.WorkspaceID, args.DocumentID, blocks.Mutation{
			Action:        args.Action,
			Blocks:        args.Blocks,
			Block:         args.Block,
			BlockID:       args.BlockID,
			ParentBlockID: args.ParentBlockID,
			Placement:     args.Placement,
		})
		if err != nil {
			if errors.Is(err, documents.ErrBlockNotFound) {
				return toolErrorResult("target blockId not found in document"), nil
			}
			return toolErrorResult(err.Error()), nil
		}
		return toolJSONResult(formatDocumentResponse(doc)), nil

	case "move_document":
		if !authCtx.Key.CanWrite() {
			return toolErrorResult("API key is read-only"), nil
		}
		var args struct {
			WorkspaceID string `json:"workspaceId"`
			DocumentID  string `json:"documentId"`
			ParentID    string `json:"parentId"`
			Position    int    `json:"position"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || strings.TrimSpace(args.WorkspaceID) == "" || strings.TrimSpace(args.DocumentID) == "" || strings.TrimSpace(args.ParentID) == "" {
			return toolErrorResult("workspaceId, documentId, and parentId are required"), nil
		}
		if !authCtx.Key.CanAccessWorkspace(args.WorkspaceID) {
			return toolErrorResult("API key does not have access to this workspace"), nil
		}
		if err := s.documents.Move(ctx, authCtx.User.ID, args.WorkspaceID, args.DocumentID, args.ParentID, args.Position); err != nil {
			return toolErrorResult(err.Error()), nil
		}
		return toolJSONResult(map[string]any{"moved": true}), nil

	case "delete_document":
		if !authCtx.Key.CanWrite() {
			return toolErrorResult("API key is read-only"), nil
		}
		var args struct {
			WorkspaceID string `json:"workspaceId"`
			DocumentID  string `json:"documentId"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || strings.TrimSpace(args.WorkspaceID) == "" || strings.TrimSpace(args.DocumentID) == "" {
			return toolErrorResult("workspaceId and documentId are required"), nil
		}
		if !authCtx.Key.CanAccessWorkspace(args.WorkspaceID) {
			return toolErrorResult("API key does not have access to this workspace"), nil
		}
		if err := s.documents.Delete(ctx, authCtx.User.ID, args.WorkspaceID, args.DocumentID); err != nil {
			return toolErrorResult(err.Error()), nil
		}
		return toolJSONResult(map[string]any{"trashed": true}), nil

	case "restore_document":
		if !authCtx.Key.CanWrite() {
			return toolErrorResult("API key is read-only"), nil
		}
		var args struct {
			WorkspaceID string `json:"workspaceId"`
			DocumentID  string `json:"documentId"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || strings.TrimSpace(args.WorkspaceID) == "" || strings.TrimSpace(args.DocumentID) == "" {
			return toolErrorResult("workspaceId and documentId are required"), nil
		}
		if !authCtx.Key.CanAccessWorkspace(args.WorkspaceID) {
			return toolErrorResult("API key does not have access to this workspace"), nil
		}
		doc, err := s.documents.Restore(ctx, authCtx.User.ID, args.WorkspaceID, args.DocumentID)
		if err != nil {
			return toolErrorResult(err.Error()), nil
		}
		return toolJSONResult(formatDocumentResponse(doc)), nil

	default:
		return nil, &rpcError{Code: -32602, Message: fmt.Sprintf("unknown tool: %s", name)}
	}
}

func formatDocumentResponse(doc documents.Document) map[string]any {
	parsedBlocks, err := blocks.Parse([]byte(doc.ContentJSON))
	if err != nil {
		parsedBlocks = []blocks.Block{}
	}
	return map[string]any{
		"id":          doc.ID,
		"workspaceId": doc.WorkspaceID,
		"parentId":    doc.ParentID,
		"isRoot":      doc.IsRoot,
		"title":       doc.Title,
		"icon":        doc.Icon,
		"position":    doc.Position,
		"createdAt":   doc.CreatedAt,
		"updatedAt":   doc.UpdatedAt,
		"contentText": doc.ContentText,
		"blocks":      parsedBlocks,
	}
}

func toolJSONResult(payload any) map[string]any {
	raw, _ := json.Marshal(payload)
	return map[string]any{
		"content": []map[string]any{
			{
				"type": "text",
				"text": string(raw),
			},
		},
		"isError": false,
	}
}

func toolErrorResult(msg string) map[string]any {
	return map[string]any{
		"content": []map[string]any{
			{
				"type": "text",
				"text": msg,
			},
		},
		"isError": true,
	}
}

func extractBearerToken(header string) (string, bool) {
	header = strings.TrimSpace(header)
	if len(header) < 8 || !strings.EqualFold(header[:7], "Bearer ") {
		return "", false
	}
	token := strings.TrimSpace(header[7:])
	return token, token != ""
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func toolDefinitions() []toolDefinition {
	return []toolDefinition{
		{
			Name:        "get_block_schema",
			Description: "Return kibinotes' canonical BlockNote Block[] JSON Schema and examples (including custom inline elements like pageLink).",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "list_workspaces",
			Description: "List workspaces accessible to this API key, including each workspace's rootDocumentId.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "list_documents",
			Description: "List the active document hierarchy (tree) inside a workspace.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"workspaceId"},
				"properties": map[string]any{
					"workspaceId": map[string]any{"type": "string", "description": "Workspace UUID"},
				},
			},
		},
		{
			Name:        "search_documents",
			Description: "Full-text search across active documents in a workspace.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"workspaceId", "query"},
				"properties": map[string]any{
					"workspaceId": map[string]any{"type": "string", "description": "Workspace UUID"},
					"query":       map[string]any{"type": "string", "description": "Search query string"},
				},
			},
		},
		{
			Name:        "get_document",
			Description: "Fetch a full active document including metadata, contentText, and canonical BlockNote blocks JSON array with stable block ids.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"workspaceId", "documentId"},
				"properties": map[string]any{
					"workspaceId": map[string]any{"type": "string", "description": "Workspace UUID"},
					"documentId":  map[string]any{"type": "string", "description": "Document UUID"},
				},
			},
		},
		{
			Name:        "list_trash",
			Description: "List documents currently in Trash for a workspace.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"workspaceId"},
				"properties": map[string]any{
					"workspaceId": map[string]any{"type": "string", "description": "Workspace UUID"},
				},
			},
		},
		{
			Name:        "create_document",
			Description: "Create a new child document under parentId with optional icon and BlockNote blocks JSON array.",
			write:       true,
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"workspaceId", "parentId", "title"},
				"properties": map[string]any{
					"workspaceId": map[string]any{"type": "string"},
					"parentId":    map[string]any{"type": "string", "description": "Active parent document UUID (use workspace rootDocumentId for top-level pages)"},
					"title":       map[string]any{"type": "string"},
					"icon":        map[string]any{"type": "string", "description": "Optional Iconify icon token"},
					"blocks":      map[string]any{"type": "array", "description": "Optional BlockNote Block[] JSON array (see get_block_schema)", "items": map[string]any{"type": "object"}},
				},
			},
		},
		{
			Name:        "update_document",
			Description: "Update a document's title, icon, and/or replace its entire blocks JSON array. Prefer mutate_blocks for partial edits.",
			write:       true,
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"workspaceId", "documentId"},
				"properties": map[string]any{
					"workspaceId": map[string]any{"type": "string"},
					"documentId":  map[string]any{"type": "string"},
					"title":       map[string]any{"type": "string"},
					"icon":        map[string]any{"type": "string"},
					"blocks":      map[string]any{"type": "array", "description": "Full replacement BlockNote Block[] JSON array", "items": map[string]any{"type": "object"}},
				},
			},
		},
		{
			Name:        "mutate_blocks",
			Description: "Surgically edit blocks inside a document (append, insert before/after/inside a blockId, update a block by blockId, or delete a block by blockId) without touching other blocks or custom elements.",
			write:       true,
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"workspaceId", "documentId", "action"},
				"properties": map[string]any{
					"workspaceId":   map[string]any{"type": "string"},
					"documentId":    map[string]any{"type": "string"},
					"action":        map[string]any{"type": "string", "enum": []string{"append", "insert", "update", "delete"}},
					"blocks":        map[string]any{"type": "array", "description": "Blocks to append or insert", "items": map[string]any{"type": "object"}},
					"block":         map[string]any{"type": "object", "description": "Single block object (for update, or shorthand for append/insert)"},
					"blockId":       map[string]any{"type": "string", "description": "Target block id (required for insert, update, delete)"},
					"parentBlockId": map[string]any{"type": "string", "description": "Optional parent block id for append (appends as children)"},
					"placement":     map[string]any{"type": "string", "enum": []string{"before", "after", "inside"}, "description": "Placement relative to blockId for insert (default: after)"},
				},
			},
		},
		{
			Name:        "move_document",
			Description: "Move or reorder a non-root document to a new parentId and zero-based position.",
			write:       true,
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"workspaceId", "documentId", "parentId", "position"},
				"properties": map[string]any{
					"workspaceId": map[string]any{"type": "string"},
					"documentId":  map[string]any{"type": "string"},
					"parentId":    map[string]any{"type": "string"},
					"position":    map[string]any{"type": "integer", "minimum": 0},
				},
			},
		},
		{
			Name:        "delete_document",
			Description: "Soft-delete a non-root document (and its descendants) into Trash.",
			write:       true,
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"workspaceId", "documentId"},
				"properties": map[string]any{
					"workspaceId": map[string]any{"type": "string"},
					"documentId":  map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "restore_document",
			Description: "Restore a trashed document (and its trashed descendants) back into the active tree.",
			write:       true,
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"workspaceId", "documentId"},
				"properties": map[string]any{
					"workspaceId": map[string]any{"type": "string"},
					"documentId":  map[string]any{"type": "string"},
				},
			},
		},
	}
}
