package workspaces

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

var (
	ErrNotFound      = errors.New("workspace not found")
	ErrInvalidName   = errors.New("workspace name must be 1-80 characters")
	ErrInvalidInput  = errors.New("invalid workspace input")
	ErrLastWorkspace = errors.New("cannot delete your last remaining workspace")
)

var allowedColors = map[string]bool{
	"":        true,
	"none":    true,
	"default": true,
	"slate":   true,
	"red":     true,
	"orange":  true,
	"amber":   true,
	"green":   true,
	"teal":    true,
	"blue":    true,
	"indigo":  true,
	"purple":  true,
	"pink":    true,
}

type Workspace struct {
	ID             string `json:"id"`
	OwnerID        string `json:"ownerId"`
	Name           string `json:"name"`
	Icon           string `json:"icon"`
	Color          string `json:"color"`
	RootDocumentID string `json:"rootDocumentId"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

type UpdateInput struct {
	Name  *string
	Icon  *string
	Color *string
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) List(ctx context.Context, ownerID string) ([]Workspace, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT w.id, w.owner_id, w.name, w.icon, w.color, d.id, w.created_at, w.updated_at
		 FROM workspaces w
		 JOIN documents d ON d.workspace_id = w.id AND d.is_root = 1
		 WHERE w.owner_id = ?
		 ORDER BY w.created_at ASC, w.id ASC`,
		ownerID,
	)
	if err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}
	defer rows.Close()

	items := make([]Workspace, 0)
	for rows.Next() {
		var w Workspace
		if err := rows.Scan(&w.ID, &w.OwnerID, &w.Name, &w.Icon, &w.Color, &w.RootDocumentID, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan workspace: %w", err)
		}
		items = append(items, w)
	}
	return items, rows.Err()
}

func (r *Repository) Create(ctx context.Context, ownerID, name string) (Workspace, error) {
	name = strings.TrimSpace(name)
	if len(name) == 0 || len(name) > 80 {
		return Workspace{}, ErrInvalidName
	}

	workspaceID := uuid.NewString()
	rootDocID := uuid.NewString()

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Workspace{}, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO workspaces (id, owner_id, name) VALUES (?, ?, ?)`,
		workspaceID, ownerID, name,
	); err != nil {
		return Workspace{}, fmt.Errorf("insert workspace: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO documents (id, workspace_id, parent_id, is_root, title, content_json, content_text, position)
		 VALUES (?, ?, NULL, 1, ?, '[]', '', 0)`,
		rootDocID, workspaceID, name,
	); err != nil {
		return Workspace{}, fmt.Errorf("insert root document: %w", err)
	}

	var w Workspace
	if err := tx.QueryRowContext(
		ctx,
		`SELECT w.id, w.owner_id, w.name, w.icon, w.color, d.id, w.created_at, w.updated_at
		 FROM workspaces w
		 JOIN documents d ON d.workspace_id = w.id AND d.is_root = 1
		 WHERE w.id = ?`,
		workspaceID,
	).Scan(&w.ID, &w.OwnerID, &w.Name, &w.Icon, &w.Color, &w.RootDocumentID, &w.CreatedAt, &w.UpdatedAt); err != nil {
		return Workspace{}, fmt.Errorf("load workspace: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Workspace{}, err
	}
	return w, nil
}

func (r *Repository) Update(ctx context.Context, ownerID, workspaceID string, input UpdateInput) (Workspace, error) {
	if input.Name == nil && input.Icon == nil && input.Color == nil {
		return Workspace{}, ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Workspace{}, err
	}
	defer tx.Rollback()

	var current Workspace
	if err := tx.QueryRowContext(
		ctx,
		`SELECT w.id, w.owner_id, w.name, w.icon, w.color, d.id, w.created_at, w.updated_at
		 FROM workspaces w
		 JOIN documents d ON d.workspace_id = w.id AND d.is_root = 1
		 WHERE w.id = ? AND w.owner_id = ?`,
		workspaceID, ownerID,
	).Scan(
		&current.ID, &current.OwnerID, &current.Name, &current.Icon, &current.Color,
		&current.RootDocumentID, &current.CreatedAt, &current.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Workspace{}, ErrNotFound
		}
		return Workspace{}, fmt.Errorf("load workspace: %w", err)
	}

	name := current.Name
	if input.Name != nil {
		trimmed := strings.TrimSpace(*input.Name)
		if len(trimmed) == 0 || len(trimmed) > 80 {
			return Workspace{}, ErrInvalidName
		}
		name = trimmed
	}

	icon := current.Icon
	if input.Icon != nil {
		trimmed := strings.TrimSpace(*input.Icon)
		if !isValidIconName(trimmed) {
			return Workspace{}, ErrInvalidInput
		}
		icon = trimmed
	}

	color := current.Color
	if input.Color != nil {
		trimmed := strings.TrimSpace(*input.Color)
		if !allowedColors[trimmed] {
			return Workspace{}, ErrInvalidInput
		}
		if trimmed == "default" {
			trimmed = ""
		}
		color = trimmed
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE workspaces SET name = ?, icon = ?, color = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND owner_id = ?`,
		name, icon, color, workspaceID, ownerID,
	); err != nil {
		return Workspace{}, fmt.Errorf("update workspace: %w", err)
	}

	var updated Workspace
	if err := tx.QueryRowContext(
		ctx,
		`SELECT w.id, w.owner_id, w.name, w.icon, w.color, d.id, w.created_at, w.updated_at
		 FROM workspaces w
		 JOIN documents d ON d.workspace_id = w.id AND d.is_root = 1
		 WHERE w.id = ? AND w.owner_id = ?`,
		workspaceID, ownerID,
	).Scan(
		&updated.ID, &updated.OwnerID, &updated.Name, &updated.Icon, &updated.Color,
		&updated.RootDocumentID, &updated.CreatedAt, &updated.UpdatedAt,
	); err != nil {
		return Workspace{}, fmt.Errorf("reload workspace: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Workspace{}, err
	}
	return updated, nil
}

func (r *Repository) Rename(ctx context.Context, ownerID, workspaceID, name string) (Workspace, error) {
	return r.Update(ctx, ownerID, workspaceID, UpdateInput{Name: &name})
}

func (r *Repository) Delete(ctx context.Context, ownerID, workspaceID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(
		ctx,
		`SELECT 1 FROM workspaces WHERE id = ? AND owner_id = ?`,
		workspaceID, ownerID,
	).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	var count int
	if err := tx.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM workspaces WHERE owner_id = ?`,
		ownerID,
	).Scan(&count); err != nil {
		return err
	}
	if count <= 1 {
		return ErrLastWorkspace
	}

	// Clean up FTS index explicitly since ON DELETE CASCADE does not fire SQLite triggers.
	if _, err := tx.ExecContext(ctx, `DELETE FROM documents_fts WHERE workspace_id = ?`, workspaceID); err != nil {
		return fmt.Errorf("delete workspace fts entries: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM workspaces WHERE id = ? AND owner_id = ?`, workspaceID, ownerID); err != nil {
		return fmt.Errorf("delete workspace: %w", err)
	}

	return tx.Commit()
}

func isValidIconName(icon string) bool {
	if len(icon) > 96 {
		return false
	}
	for _, r := range icon {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '-' && r != ':' {
			return false
		}
	}
	return true
}
