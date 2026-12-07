package apikeys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"kibinotes/internal/auth"

	"github.com/google/uuid"
)

const (
	PermissionRead  = "read"
	PermissionWrite = "write"
	tokenPrefix     = "kbn_"
)

var (
	ErrInvalidInput     = errors.New("invalid API key input")
	ErrNotFound         = errors.New("API key not found")
	ErrInvalidKey       = errors.New("invalid API key")
	ErrInvalidWorkspace = errors.New("one or more selected workspaces do not exist")
)

type APIKey struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	KeyPrefix     string   `json:"keyPrefix"`
	AllowAPI      bool     `json:"allowApi"`
	AllowMCP      bool     `json:"allowMcp"`
	Permission    string   `json:"permission"`
	AllWorkspaces bool     `json:"allWorkspaces"`
	WorkspaceIDs  []string `json:"workspaceIds"`
	LastUsedAt    *string  `json:"lastUsedAt,omitempty"`
	CreatedAt     string   `json:"createdAt"`
}

func (k APIKey) CanWrite() bool {
	return k.Permission == PermissionWrite
}

func (k APIKey) CanAccessWorkspace(workspaceID string) bool {
	if k.AllWorkspaces {
		return true
	}
	return slices.Contains(k.WorkspaceIDs, workspaceID)
}

type CreateInput struct {
	Name          string
	AllowAPI      bool
	AllowMCP      bool
	Permission    string
	AllWorkspaces bool
	WorkspaceIDs  []string
}

type CreateResult struct {
	Key    APIKey `json:"key"`
	Secret string `json:"secret"`
}

type AuthContext struct {
	User auth.User
	Key  APIKey
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, userID string, input CreateInput) (CreateResult, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len(name) > 80 {
		return CreateResult{}, fmt.Errorf("%w: name must be 1 to 80 characters", ErrInvalidInput)
	}
	if !input.AllowAPI && !input.AllowMCP {
		return CreateResult{}, fmt.Errorf("%w: key must allow API, MCP, or both", ErrInvalidInput)
	}
	perm := strings.ToLower(strings.TrimSpace(input.Permission))
	if perm != PermissionRead && perm != PermissionWrite {
		return CreateResult{}, fmt.Errorf("%w: permission must be 'read' or 'write'", ErrInvalidInput)
	}

	var uniqueWorkspaceIDs []string
	if !input.AllWorkspaces {
		seen := make(map[string]struct{}, len(input.WorkspaceIDs))
		for _, id := range input.WorkspaceIDs {
			trimmed := strings.TrimSpace(id)
			if trimmed == "" {
				continue
			}
			if _, ok := seen[trimmed]; !ok {
				seen[trimmed] = struct{}{}
				uniqueWorkspaceIDs = append(uniqueWorkspaceIDs, trimmed)
			}
		}
		if len(uniqueWorkspaceIDs) == 0 {
			return CreateResult{}, fmt.Errorf("%w: select at least one workspace or enable all workspaces", ErrInvalidInput)
		}
	} else {
		uniqueWorkspaceIDs = []string{}
	}

	secret, prefix, hash, err := generateKey()
	if err != nil {
		return CreateResult{}, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return CreateResult{}, err
	}
	defer tx.Rollback()

	for _, wsID := range uniqueWorkspaceIDs {
		var exists int
		err := tx.QueryRowContext(
			ctx,
			`SELECT 1 FROM workspaces WHERE id = ? AND owner_id = ?`,
			wsID, userID,
		).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return CreateResult{}, ErrInvalidWorkspace
		}
		if err != nil {
			return CreateResult{}, fmt.Errorf("verify workspace ownership: %w", err)
		}
	}

	keyID := uuid.NewString()
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO api_keys (id, user_id, name, key_prefix, key_hash, allow_api, allow_mcp, permission, all_workspaces)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		keyID,
		userID,
		name,
		prefix,
		hash,
		boolToInt(input.AllowAPI),
		boolToInt(input.AllowMCP),
		perm,
		boolToInt(input.AllWorkspaces),
	); err != nil {
		return CreateResult{}, fmt.Errorf("insert api key: %w", err)
	}

	for _, wsID := range uniqueWorkspaceIDs {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO api_key_workspaces (api_key_id, workspace_id) VALUES (?, ?)`,
			keyID, wsID,
		); err != nil {
			return CreateResult{}, fmt.Errorf("insert api key workspace: %w", err)
		}
	}

	var createdAt string
	if err := tx.QueryRowContext(ctx, `SELECT created_at FROM api_keys WHERE id = ?`, keyID).Scan(&createdAt); err != nil {
		return CreateResult{}, fmt.Errorf("load api key created_at: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return CreateResult{}, err
	}

	return CreateResult{
		Key: APIKey{
			ID:            keyID,
			Name:          name,
			KeyPrefix:     prefix,
			AllowAPI:      input.AllowAPI,
			AllowMCP:      input.AllowMCP,
			Permission:    perm,
			AllWorkspaces: input.AllWorkspaces,
			WorkspaceIDs:  uniqueWorkspaceIDs,
			CreatedAt:     createdAt,
		},
		Secret: secret,
	}, nil
}

func (r *Repository) List(ctx context.Context, userID string) ([]APIKey, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, name, key_prefix, allow_api, allow_mcp, permission, all_workspaces, last_used_at, created_at
		 FROM api_keys
		 WHERE user_id = ?
		 ORDER BY created_at DESC, id DESC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	defer rows.Close()

	keys := make([]APIKey, 0)
	byID := make(map[string]int)
	for rows.Next() {
		var k APIKey
		var allowAPI, allowMCP, allWS int
		var lastUsed sql.NullString
		if err := rows.Scan(&k.ID, &k.Name, &k.KeyPrefix, &allowAPI, &allowMCP, &k.Permission, &allWS, &lastUsed, &k.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan api key: %w", err)
		}
		k.AllowAPI = allowAPI == 1
		k.AllowMCP = allowMCP == 1
		k.AllWorkspaces = allWS == 1
		k.WorkspaceIDs = []string{}
		if lastUsed.Valid {
			v := lastUsed.String
			k.LastUsedAt = &v
		}
		byID[k.ID] = len(keys)
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return keys, nil
	}

	wsRows, err := r.db.QueryContext(
		ctx,
		`SELECT akw.api_key_id, akw.workspace_id
		 FROM api_key_workspaces akw
		 JOIN api_keys ak ON ak.id = akw.api_key_id
		 WHERE ak.user_id = ?
		 ORDER BY akw.workspace_id ASC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list api key workspaces: %w", err)
	}
	defer wsRows.Close()

	for wsRows.Next() {
		var keyID, wsID string
		if err := wsRows.Scan(&keyID, &wsID); err != nil {
			return nil, fmt.Errorf("scan api key workspace: %w", err)
		}
		if idx, ok := byID[keyID]; ok {
			keys[idx].WorkspaceIDs = append(keys[idx].WorkspaceIDs, wsID)
		}
	}
	if err := wsRows.Err(); err != nil {
		return nil, err
	}

	return keys, nil
}

func (r *Repository) Delete(ctx context.Context, userID, keyID string) error {
	res, err := r.db.ExecContext(
		ctx,
		`DELETE FROM api_keys WHERE id = ? AND user_id = ?`,
		keyID, userID,
	)
	if err != nil {
		return fmt.Errorf("delete api key: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) Authenticate(ctx context.Context, secret string) (AuthContext, error) {
	secret = strings.TrimSpace(secret)
	if !strings.HasPrefix(secret, tokenPrefix) || len(secret) < len(tokenPrefix)+16 {
		return AuthContext{}, ErrInvalidKey
	}

	hash := hashSecret(secret)
	var out AuthContext
	var allowAPI, allowMCP, allWS int
	var lastUsed sql.NullString
	err := r.db.QueryRowContext(
		ctx,
		`SELECT ak.id, ak.name, ak.key_prefix, ak.allow_api, ak.allow_mcp, ak.permission, ak.all_workspaces, ak.last_used_at, ak.created_at,
		        u.id, u.username, u.created_at
		 FROM api_keys ak
		 JOIN users u ON u.id = ak.user_id
		 WHERE ak.key_hash = ?`,
		hash,
	).Scan(
		&out.Key.ID,
		&out.Key.Name,
		&out.Key.KeyPrefix,
		&allowAPI,
		&allowMCP,
		&out.Key.Permission,
		&allWS,
		&lastUsed,
		&out.Key.CreatedAt,
		&out.User.ID,
		&out.User.Username,
		&out.User.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return AuthContext{}, ErrInvalidKey
	}
	if err != nil {
		return AuthContext{}, fmt.Errorf("authenticate api key: %w", err)
	}

	out.Key.AllowAPI = allowAPI == 1
	out.Key.AllowMCP = allowMCP == 1
	out.Key.AllWorkspaces = allWS == 1
	out.Key.WorkspaceIDs = []string{}
	if lastUsed.Valid {
		v := lastUsed.String
		out.Key.LastUsedAt = &v
	}

	if !out.Key.AllWorkspaces {
		rows, err := r.db.QueryContext(
			ctx,
			`SELECT workspace_id FROM api_key_workspaces WHERE api_key_id = ? ORDER BY workspace_id ASC`,
			out.Key.ID,
		)
		if err != nil {
			return AuthContext{}, fmt.Errorf("load api key workspaces: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var wsID string
			if err := rows.Scan(&wsID); err != nil {
				return AuthContext{}, err
			}
			out.Key.WorkspaceIDs = append(out.Key.WorkspaceIDs, wsID)
		}
		if err := rows.Err(); err != nil {
			return AuthContext{}, err
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = r.db.ExecContext(ctx, `UPDATE api_keys SET last_used_at = ? WHERE id = ?`, now, out.Key.ID)
	out.Key.LastUsedAt = &now

	return out, nil
}

func generateKey() (secret, prefix, hash string, err error) {
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return "", "", "", fmt.Errorf("generate api key bytes: %w", err)
	}
	secret = tokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	prefix = secret[:12]
	hash = hashSecret(secret)
	return secret, prefix, hash, nil
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
