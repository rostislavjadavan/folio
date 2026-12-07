package documents

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"kibinotes/internal/blocks"

	"github.com/google/uuid"
)

const TrashRetention = 30 * 24 * time.Hour

var (
	ErrWorkspaceNotFound = errors.New("workspace not found")
	ErrNotFound          = errors.New("document not found")
	ErrParentNotFound    = errors.New("parent document not found")
	ErrRootImmutable     = errors.New("root document cannot be moved or deleted")
	ErrCycle             = errors.New("cannot move a document into itself or one of its descendants")
	ErrInvalidInput      = errors.New("invalid document input")
	ErrInTrash           = errors.New("document is in trash and must be restored before editing")
	ErrBlockNotFound     = errors.New("block not found")
)

type TreeItem struct {
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspaceId"`
	ParentID    *string `json:"parentId"`
	IsRoot      bool    `json:"isRoot"`
	Title       string  `json:"title"`
	Icon        string  `json:"icon"`
	Position    int     `json:"position"`
	UpdatedAt   string  `json:"updatedAt"`
}

type Document struct {
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspaceId"`
	ParentID    *string `json:"parentId"`
	IsRoot      bool    `json:"isRoot"`
	Title       string  `json:"title"`
	Icon        string  `json:"icon"`
	ContentJSON string  `json:"contentJson"`
	ContentText string  `json:"contentText"`
	Position    int     `json:"position"`
	DeletedAt   *string `json:"deletedAt,omitempty"`
	CreatedAt   string  `json:"createdAt"`
	UpdatedAt   string  `json:"updatedAt"`
}

type TrashItem struct {
	ID              string  `json:"id"`
	WorkspaceID     string  `json:"workspaceId"`
	ParentID        *string `json:"parentId"`
	Title           string  `json:"title"`
	Icon            string  `json:"icon"`
	DeletedAt       string  `json:"deletedAt"`
	ExpiresAt       string  `json:"expiresAt"`
	DescendantCount int     `json:"descendantCount"`
}

type CreateInput struct {
	ParentID    string
	Title       string
	Icon        string
	ContentJSON string
	ContentText *string
}

type UpdateInput struct {
	Title       *string
	Icon        *string
	ContentJSON *string
	ContentText *string
}

type SearchResult struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parentId"`
	Title    string  `json:"title"`
	Icon     string  `json:"icon"`
	Snippet  string  `json:"snippet"`
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func verifyWorkspaceOwner(ctx context.Context, q queryRower, ownerID, workspaceID string) error {
	var exists int
	err := q.QueryRowContext(
		ctx,
		`SELECT 1 FROM workspaces WHERE id = ? AND owner_id = ?`,
		workspaceID, ownerID,
	).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrWorkspaceNotFound
	}
	return err
}

func (r *Repository) ListTree(ctx context.Context, ownerID, workspaceID string) ([]TreeItem, error) {
	if err := verifyWorkspaceOwner(ctx, r.db, ownerID, workspaceID); err != nil {
		return nil, err
	}

	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, workspace_id, parent_id, is_root, title, icon, position, updated_at
		 FROM documents
		 WHERE workspace_id = ? AND deleted_at IS NULL
		 ORDER BY is_root DESC, parent_id ASC, position ASC, created_at ASC, id ASC`,
		workspaceID,
	)
	if err != nil {
		return nil, fmt.Errorf("list document tree: %w", err)
	}
	defer rows.Close()

	items := make([]TreeItem, 0)
	for rows.Next() {
		var item TreeItem
		var parentID sql.NullString
		var isRoot int
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &parentID, &isRoot, &item.Title, &item.Icon, &item.Position, &item.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan tree item: %w", err)
		}
		if parentID.Valid {
			v := parentID.String
			item.ParentID = &v
		}
		item.IsRoot = isRoot == 1
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *Repository) Get(ctx context.Context, ownerID, workspaceID, docID string) (Document, error) {
	if err := verifyWorkspaceOwner(ctx, r.db, ownerID, workspaceID); err != nil {
		return Document{}, err
	}
	doc, err := loadDocument(ctx, r.db, workspaceID, docID)
	if err != nil {
		return Document{}, err
	}
	if doc.DeletedAt != nil {
		return Document{}, ErrNotFound
	}
	return doc, nil
}

func (r *Repository) Create(ctx context.Context, ownerID, workspaceID, parentID, title string) (Document, error) {
	return r.CreateWithInput(ctx, ownerID, workspaceID, CreateInput{
		ParentID: parentID,
		Title:    title,
	})
}

func (r *Repository) CreateWithInput(ctx context.Context, ownerID, workspaceID string, input CreateInput) (Document, error) {
	parentID := strings.TrimSpace(input.ParentID)
	if parentID == "" {
		return Document{}, ErrInvalidInput
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = "Untitled"
	}
	if len(title) > 200 {
		return Document{}, ErrInvalidInput
	}
	icon := strings.TrimSpace(input.Icon)
	if !isValidIconName(icon) {
		return Document{}, ErrInvalidInput
	}

	contentJSON := "[]"
	contentText := ""
	if strings.TrimSpace(input.ContentJSON) != "" {
		normalized, extracted, err := blocks.Normalize([]byte(input.ContentJSON))
		if err != nil {
			return Document{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		contentJSON = normalized
		contentText = extracted
	}
	if input.ContentText != nil {
		contentText = *input.ContentText
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Document{}, err
	}
	defer tx.Rollback()

	if err := verifyWorkspaceOwner(ctx, tx, ownerID, workspaceID); err != nil {
		return Document{}, err
	}

	var parentExists int
	if err := tx.QueryRowContext(
		ctx,
		`SELECT 1 FROM documents WHERE id = ? AND workspace_id = ? AND deleted_at IS NULL`,
		parentID, workspaceID,
	).Scan(&parentExists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Document{}, ErrParentNotFound
		}
		return Document{}, err
	}

	var nextPos int
	if err := tx.QueryRowContext(
		ctx,
		`SELECT COALESCE(MAX(position), -1) + 1 FROM documents WHERE workspace_id = ? AND parent_id = ? AND deleted_at IS NULL`,
		workspaceID, parentID,
	).Scan(&nextPos); err != nil {
		return Document{}, err
	}

	docID := uuid.NewString()
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO documents (id, workspace_id, parent_id, is_root, title, icon, content_json, content_text, position)
		 VALUES (?, ?, ?, 0, ?, ?, ?, ?, ?)`,
		docID, workspaceID, parentID, title, icon, contentJSON, contentText, nextPos,
	); err != nil {
		return Document{}, fmt.Errorf("insert document: %w", err)
	}

	doc, err := loadDocument(ctx, tx, workspaceID, docID)
	if err != nil {
		return Document{}, err
	}
	if err := tx.Commit(); err != nil {
		return Document{}, err
	}
	return doc, nil
}

func (r *Repository) Update(ctx context.Context, ownerID, workspaceID, docID string, input UpdateInput) (Document, error) {
	if input.Title == nil && input.Icon == nil && input.ContentJSON == nil && input.ContentText == nil {
		return Document{}, ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Document{}, err
	}
	defer tx.Rollback()

	if err := verifyWorkspaceOwner(ctx, tx, ownerID, workspaceID); err != nil {
		return Document{}, err
	}

	current, err := loadDocument(ctx, tx, workspaceID, docID)
	if err != nil {
		return Document{}, err
	}
	if current.DeletedAt != nil {
		return Document{}, ErrInTrash
	}

	title := current.Title
	if input.Title != nil {
		trimmed := strings.TrimSpace(*input.Title)
		if len(trimmed) > 200 {
			return Document{}, ErrInvalidInput
		}
		if trimmed == "" {
			trimmed = "Untitled"
		}
		title = trimmed
	}

	icon := current.Icon
	if input.Icon != nil {
		trimmed := strings.TrimSpace(*input.Icon)
		if !isValidIconName(trimmed) {
			return Document{}, ErrInvalidInput
		}
		icon = trimmed
	}

	contentJSON := current.ContentJSON
	contentText := current.ContentText
	if input.ContentJSON != nil {
		normalized, extracted, err := blocks.Normalize([]byte(*input.ContentJSON))
		if err != nil {
			return Document{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		contentJSON = normalized
		if input.ContentText == nil {
			contentText = extracted
		}
	}
	if input.ContentText != nil {
		contentText = *input.ContentText
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE documents
		 SET title = ?, icon = ?, content_json = ?, content_text = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND workspace_id = ?`,
		title, icon, contentJSON, contentText, docID, workspaceID,
	); err != nil {
		return Document{}, fmt.Errorf("update document: %w", err)
	}

	updated, err := loadDocument(ctx, tx, workspaceID, docID)
	if err != nil {
		return Document{}, err
	}
	if err := tx.Commit(); err != nil {
		return Document{}, err
	}
	return updated, nil
}

// MutateBlocks applies a surgical block mutation (append, insert, update, delete)
// to an active document inside a transaction, preserving all untouched blocks.
func (r *Repository) MutateBlocks(ctx context.Context, ownerID, workspaceID, docID string, mutation blocks.Mutation) (Document, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Document{}, err
	}
	defer tx.Rollback()

	if err := verifyWorkspaceOwner(ctx, tx, ownerID, workspaceID); err != nil {
		return Document{}, err
	}

	current, err := loadDocument(ctx, tx, workspaceID, docID)
	if err != nil {
		return Document{}, err
	}
	if current.DeletedAt != nil {
		return Document{}, ErrInTrash
	}

	contentJSON, contentText, err := blocks.ApplyMutation(current.ContentJSON, mutation)
	if err != nil {
		switch {
		case errors.Is(err, blocks.ErrBlockNotFound):
			return Document{}, ErrBlockNotFound
		case errors.Is(err, blocks.ErrInvalidBlocks), errors.Is(err, blocks.ErrInvalidAction):
			return Document{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		default:
			return Document{}, err
		}
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE documents
		 SET content_json = ?, content_text = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND workspace_id = ?`,
		contentJSON, contentText, docID, workspaceID,
	); err != nil {
		return Document{}, fmt.Errorf("mutate document blocks: %w", err)
	}

	updated, err := loadDocument(ctx, tx, workspaceID, docID)
	if err != nil {
		return Document{}, err
	}
	if err := tx.Commit(); err != nil {
		return Document{}, err
	}
	return updated, nil
}

func (r *Repository) Move(ctx context.Context, ownerID, workspaceID, docID, newParentID string, position int) error {
	newParentID = strings.TrimSpace(newParentID)
	if newParentID == "" {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := verifyWorkspaceOwner(ctx, tx, ownerID, workspaceID); err != nil {
		return err
	}

	doc, err := loadDocument(ctx, tx, workspaceID, docID)
	if err != nil {
		return err
	}
	if doc.IsRoot {
		return ErrRootImmutable
	}
	if doc.DeletedAt != nil {
		return ErrInTrash
	}

	if newParentID == docID {
		return ErrCycle
	}

	var parentExists int
	if err := tx.QueryRowContext(
		ctx,
		`SELECT 1 FROM documents WHERE id = ? AND workspace_id = ? AND deleted_at IS NULL`,
		newParentID, workspaceID,
	).Scan(&parentExists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrParentNotFound
		}
		return err
	}

	// Ensure docID is not an ancestor of newParentID.
	var isCycle int
	if err := tx.QueryRowContext(
		ctx,
		`WITH RECURSIVE ancestors(id, parent_id) AS (
			SELECT id, parent_id FROM documents WHERE id = ? AND workspace_id = ? AND deleted_at IS NULL
			UNION ALL
			SELECT d.id, d.parent_id
			FROM documents d
			JOIN ancestors a ON d.id = a.parent_id
			WHERE d.workspace_id = ? AND d.deleted_at IS NULL
		)
		SELECT EXISTS(SELECT 1 FROM ancestors WHERE id = ?)`,
		newParentID, workspaceID, workspaceID, docID,
	).Scan(&isCycle); err != nil {
		return fmt.Errorf("check cycle: %w", err)
	}
	if isCycle == 1 {
		return ErrCycle
	}

	oldParentID := ""
	if doc.ParentID != nil {
		oldParentID = *doc.ParentID
	}

	siblings, err := listActiveSiblingIDsExcluding(ctx, tx, workspaceID, newParentID, docID)
	if err != nil {
		return err
	}

	if position < 0 {
		position = 0
	}
	if position > len(siblings) {
		position = len(siblings)
	}

	reordered := make([]string, 0, len(siblings)+1)
	reordered = append(reordered, siblings[:position]...)
	reordered = append(reordered, docID)
	reordered = append(reordered, siblings[position:]...)

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE documents SET parent_id = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND workspace_id = ?`,
		newParentID, docID, workspaceID,
	); err != nil {
		return fmt.Errorf("update parent: %w", err)
	}

	for idx, id := range reordered {
		if _, err := tx.ExecContext(
			ctx,
			`UPDATE documents SET position = ? WHERE id = ? AND workspace_id = ?`,
			idx, id, workspaceID,
		); err != nil {
			return fmt.Errorf("reindex target siblings: %w", err)
		}
	}

	if oldParentID != "" && oldParentID != newParentID {
		oldSiblings, err := listActiveSiblingIDsExcluding(ctx, tx, workspaceID, oldParentID, docID)
		if err != nil {
			return err
		}
		for idx, id := range oldSiblings {
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE documents SET position = ? WHERE id = ? AND workspace_id = ?`,
				idx, id, workspaceID,
			); err != nil {
				return fmt.Errorf("reindex old siblings: %w", err)
			}
		}
	}

	return tx.Commit()
}

// Delete soft-deletes a non-root document and its active subtree into Trash.
func (r *Repository) Delete(ctx context.Context, ownerID, workspaceID, docID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := verifyWorkspaceOwner(ctx, tx, ownerID, workspaceID); err != nil {
		return err
	}

	doc, err := loadDocument(ctx, tx, workspaceID, docID)
	if err != nil {
		return err
	}
	if doc.IsRoot {
		return ErrRootImmutable
	}
	if doc.DeletedAt != nil {
		return nil
	}

	now := time.Now().UTC().Format(time.RFC3339)

	// Mark doc and all active descendants as trashed.
	if _, err := tx.ExecContext(
		ctx,
		`WITH RECURSIVE subtree(id) AS (
			SELECT id FROM documents WHERE id = ? AND workspace_id = ? AND deleted_at IS NULL
			UNION ALL
			SELECT d.id FROM documents d JOIN subtree s ON d.parent_id = s.id WHERE d.workspace_id = ? AND d.deleted_at IS NULL
		)
		UPDATE documents SET deleted_at = ?, updated_at = CURRENT_TIMESTAMP WHERE id IN (SELECT id FROM subtree)`,
		docID, workspaceID, workspaceID, now,
	); err != nil {
		return fmt.Errorf("soft delete subtree: %w", err)
	}

	// Remove trashed subtree from FTS5 so trashed pages do not show up in quick search.
	if _, err := tx.ExecContext(
		ctx,
		`WITH RECURSIVE subtree(id) AS (
			SELECT id FROM documents WHERE id = ? AND workspace_id = ?
			UNION ALL
			SELECT d.id FROM documents d JOIN subtree s ON d.parent_id = s.id WHERE d.workspace_id = ?
		)
		DELETE FROM documents_fts WHERE doc_id IN (SELECT id FROM subtree)`,
		docID, workspaceID, workspaceID,
	); err != nil {
		return fmt.Errorf("remove trashed subtree from fts: %w", err)
	}

	if doc.ParentID != nil {
		remaining, err := listActiveSiblingIDsExcluding(ctx, tx, workspaceID, *doc.ParentID, "")
		if err != nil {
			return err
		}
		for idx, id := range remaining {
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE documents SET position = ? WHERE id = ? AND workspace_id = ?`,
				idx, id, workspaceID,
			); err != nil {
				return fmt.Errorf("reindex remaining siblings: %w", err)
			}
		}
	}

	return tx.Commit()
}

// ListTrash purges any expired items in the workspace and returns all trashed documents.
func (r *Repository) ListTrash(ctx context.Context, ownerID, workspaceID string) ([]TrashItem, error) {
	if err := verifyWorkspaceOwner(ctx, r.db, ownerID, workspaceID); err != nil {
		return nil, err
	}

	if _, err := r.purgeExpiredWorkspace(ctx, workspaceID, time.Now().UTC().Add(-TrashRetention)); err != nil {
		return nil, err
	}

	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, workspace_id, parent_id, title, icon, deleted_at
		 FROM documents
		 WHERE workspace_id = ? AND deleted_at IS NOT NULL
		 ORDER BY deleted_at DESC, title ASC`,
		workspaceID,
	)
	if err != nil {
		return nil, fmt.Errorf("list trash: %w", err)
	}
	defer rows.Close()

	items := make([]TrashItem, 0)
	childrenByParent := make(map[string][]string)
	for rows.Next() {
		var item TrashItem
		var parentID sql.NullString
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &parentID, &item.Title, &item.Icon, &item.DeletedAt); err != nil {
			return nil, fmt.Errorf("scan trash item: %w", err)
		}
		if parentID.Valid {
			v := parentID.String
			item.ParentID = &v
			childrenByParent[v] = append(childrenByParent[v], item.ID)
		}
		if deletedTime, err := time.Parse(time.RFC3339, item.DeletedAt); err == nil {
			item.ExpiresAt = deletedTime.Add(TrashRetention).Format(time.RFC3339)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var countDescendants func(id string) int
	countDescendants = func(id string) int {
		kids := childrenByParent[id]
		total := len(kids)
		for _, k := range kids {
			total += countDescendants(k)
		}
		return total
	}
	for i := range items {
		items[i].DescendantCount = countDescendants(items[i].ID)
	}

	return items, nil
}

// Restore moves a trashed document (and its trashed descendants) back into the active tree.
// If its original parent is also trashed or missing, it is reparented under the workspace root.
func (r *Repository) Restore(ctx context.Context, ownerID, workspaceID, docID string) (Document, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Document{}, err
	}
	defer tx.Rollback()

	if err := verifyWorkspaceOwner(ctx, tx, ownerID, workspaceID); err != nil {
		return Document{}, err
	}

	doc, err := loadDocument(ctx, tx, workspaceID, docID)
	if err != nil {
		return Document{}, err
	}
	if doc.DeletedAt == nil {
		return doc, nil
	}

	// Determine active target parent (original parent if active, else workspace root).
	targetParentID := ""
	if doc.ParentID != nil {
		var activeParent int
		err := tx.QueryRowContext(
			ctx,
			`SELECT 1 FROM documents WHERE id = ? AND workspace_id = ? AND deleted_at IS NULL`,
			*doc.ParentID, workspaceID,
		).Scan(&activeParent)
		if err == nil {
			targetParentID = *doc.ParentID
		} else if !errors.Is(err, sql.ErrNoRows) {
			return Document{}, err
		}
	}
	if targetParentID == "" {
		if err := tx.QueryRowContext(
			ctx,
			`SELECT id FROM documents WHERE workspace_id = ? AND is_root = 1`,
			workspaceID,
		).Scan(&targetParentID); err != nil {
			return Document{}, fmt.Errorf("find root document: %w", err)
		}
	}

	var nextPos int
	if err := tx.QueryRowContext(
		ctx,
		`SELECT COALESCE(MAX(position), -1) + 1 FROM documents WHERE workspace_id = ? AND parent_id = ? AND deleted_at IS NULL`,
		workspaceID, targetParentID,
	).Scan(&nextPos); err != nil {
		return Document{}, err
	}

	// Restore doc and its entire trashed subtree.
	if _, err := tx.ExecContext(
		ctx,
		`WITH RECURSIVE subtree(id) AS (
			SELECT id FROM documents WHERE id = ? AND workspace_id = ?
			UNION ALL
			SELECT d.id FROM documents d JOIN subtree s ON d.parent_id = s.id WHERE d.workspace_id = ?
		)
		UPDATE documents SET deleted_at = NULL, updated_at = CURRENT_TIMESTAMP WHERE id IN (SELECT id FROM subtree)`,
		docID, workspaceID, workspaceID,
	); err != nil {
		return Document{}, fmt.Errorf("restore subtree: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE documents SET parent_id = ?, position = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND workspace_id = ?`,
		targetParentID, nextPos, docID, workspaceID,
	); err != nil {
		return Document{}, fmt.Errorf("reparent restored document: %w", err)
	}

	// Re-index restored subtree in FTS5.
	if _, err := tx.ExecContext(
		ctx,
		`WITH RECURSIVE subtree(id) AS (
			SELECT id FROM documents WHERE id = ? AND workspace_id = ?
			UNION ALL
			SELECT d.id FROM documents d JOIN subtree s ON d.parent_id = s.id WHERE d.workspace_id = ?
		)
		DELETE FROM documents_fts WHERE doc_id IN (SELECT id FROM subtree)`,
		docID, workspaceID, workspaceID,
	); err != nil {
		return Document{}, fmt.Errorf("clear restored fts before reinsert: %w", err)
	}
	if _, err := tx.ExecContext(
		ctx,
		`WITH RECURSIVE subtree(id) AS (
			SELECT id FROM documents WHERE id = ? AND workspace_id = ?
			UNION ALL
			SELECT d.id FROM documents d JOIN subtree s ON d.parent_id = s.id WHERE d.workspace_id = ?
		)
		INSERT INTO documents_fts(doc_id, workspace_id, title, content_text)
		SELECT id, workspace_id, title, content_text FROM documents WHERE id IN (SELECT id FROM subtree)`,
		docID, workspaceID, workspaceID,
	); err != nil {
		return Document{}, fmt.Errorf("reindex restored subtree in fts: %w", err)
	}

	restored, err := loadDocument(ctx, tx, workspaceID, docID)
	if err != nil {
		return Document{}, err
	}
	if err := tx.Commit(); err != nil {
		return Document{}, err
	}
	return restored, nil
}

// PermanentDelete permanently removes a trashed document and its subtree.
func (r *Repository) PermanentDelete(ctx context.Context, ownerID, workspaceID, docID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := verifyWorkspaceOwner(ctx, tx, ownerID, workspaceID); err != nil {
		return err
	}

	doc, err := loadDocument(ctx, tx, workspaceID, docID)
	if err != nil {
		return err
	}
	if doc.IsRoot {
		return ErrRootImmutable
	}
	if doc.DeletedAt == nil {
		return ErrInvalidInput
	}

	if _, err := tx.ExecContext(
		ctx,
		`WITH RECURSIVE subtree(id) AS (
			SELECT id FROM documents WHERE id = ? AND workspace_id = ?
			UNION ALL
			SELECT d.id FROM documents d JOIN subtree s ON d.parent_id = s.id WHERE d.workspace_id = ?
		)
		DELETE FROM documents_fts WHERE doc_id IN (SELECT id FROM subtree)`,
		docID, workspaceID, workspaceID,
	); err != nil {
		return fmt.Errorf("cleanup permanent delete fts: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM documents WHERE id = ? AND workspace_id = ?`,
		docID, workspaceID,
	); err != nil {
		return fmt.Errorf("permanent delete document: %w", err)
	}

	return tx.Commit()
}

// EmptyTrash permanently deletes all trashed documents in a workspace.
func (r *Repository) EmptyTrash(ctx context.Context, ownerID, workspaceID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := verifyWorkspaceOwner(ctx, tx, ownerID, workspaceID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM documents_fts WHERE doc_id IN (SELECT id FROM documents WHERE workspace_id = ? AND deleted_at IS NOT NULL)`,
		workspaceID,
	); err != nil {
		return fmt.Errorf("cleanup empty trash fts: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM documents WHERE workspace_id = ? AND deleted_at IS NOT NULL AND is_root = 0`,
		workspaceID,
	); err != nil {
		return fmt.Errorf("empty trash: %w", err)
	}

	return tx.Commit()
}

// PurgeExpired permanently deletes all trashed documents older than TrashRetention (30 days).
func (r *Repository) PurgeExpired(ctx context.Context) (int64, error) {
	return r.PurgeExpiredBefore(ctx, time.Now().UTC().Add(-TrashRetention))
}

// PurgeExpiredBefore permanently deletes trashed documents whose deleted_at is at or before cutoff.
func (r *Repository) PurgeExpiredBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	cutoffStr := cutoff.UTC().Format(time.RFC3339)

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM documents_fts WHERE doc_id IN (
			SELECT id FROM documents WHERE deleted_at IS NOT NULL AND deleted_at <= ?
		)`,
		cutoffStr,
	); err != nil {
		return 0, fmt.Errorf("purge expired fts: %w", err)
	}

	res, err := tx.ExecContext(
		ctx,
		`DELETE FROM documents WHERE deleted_at IS NOT NULL AND deleted_at <= ? AND is_root = 0`,
		cutoffStr,
	)
	if err != nil {
		return 0, fmt.Errorf("purge expired documents: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return affected, nil
}

func (r *Repository) purgeExpiredWorkspace(ctx context.Context, workspaceID string, cutoff time.Time) (int64, error) {
	cutoffStr := cutoff.UTC().Format(time.RFC3339)

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM documents_fts WHERE doc_id IN (
			SELECT id FROM documents WHERE workspace_id = ? AND deleted_at IS NOT NULL AND deleted_at <= ?
		)`,
		workspaceID, cutoffStr,
	); err != nil {
		return 0, fmt.Errorf("purge workspace expired fts: %w", err)
	}

	res, err := tx.ExecContext(
		ctx,
		`DELETE FROM documents WHERE workspace_id = ? AND deleted_at IS NOT NULL AND deleted_at <= ? AND is_root = 0`,
		workspaceID, cutoffStr,
	)
	if err != nil {
		return 0, fmt.Errorf("purge workspace expired documents: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return affected, nil
}

func (r *Repository) Search(ctx context.Context, ownerID, workspaceID, rawQuery string) ([]SearchResult, error) {
	if err := verifyWorkspaceOwner(ctx, r.db, ownerID, workspaceID); err != nil {
		return nil, err
	}

	ftsQuery := buildFTSQuery(rawQuery)
	if ftsQuery == "" {
		return []SearchResult{}, nil
	}

	rows, err := r.db.QueryContext(
		ctx,
		`SELECT d.id, d.parent_id, d.title, d.icon,
		        snippet(documents_fts, 3, '', '', '…', 20)
		 FROM documents_fts
		 JOIN documents d ON d.id = documents_fts.doc_id
		 WHERE d.workspace_id = ? AND d.deleted_at IS NULL AND documents_fts MATCH ?
		 ORDER BY bm25(documents_fts, 0.0, 0.0, 5.0, 1.0), d.updated_at DESC
		 LIMIT 20`,
		workspaceID, ftsQuery,
	)
	if err != nil {
		return nil, fmt.Errorf("search documents: %w", err)
	}
	defer rows.Close()

	results := make([]SearchResult, 0)
	for rows.Next() {
		var res SearchResult
		var parentID sql.NullString
		if err := rows.Scan(&res.ID, &parentID, &res.Title, &res.Icon, &res.Snippet); err != nil {
			return nil, fmt.Errorf("scan search result: %w", err)
		}
		if parentID.Valid {
			v := parentID.String
			res.ParentID = &v
		}
		results = append(results, res)
	}
	return results, rows.Err()
}

func loadDocument(ctx context.Context, q queryRower, workspaceID, docID string) (Document, error) {
	var doc Document
	var parentID sql.NullString
	var deletedAt sql.NullString
	var isRoot int
	err := q.QueryRowContext(
		ctx,
		`SELECT id, workspace_id, parent_id, is_root, title, icon, content_json, content_text, position, deleted_at, created_at, updated_at
		 FROM documents
		 WHERE id = ? AND workspace_id = ?`,
		docID, workspaceID,
	).Scan(
		&doc.ID, &doc.WorkspaceID, &parentID, &isRoot,
		&doc.Title, &doc.Icon, &doc.ContentJSON, &doc.ContentText,
		&doc.Position, &deletedAt, &doc.CreatedAt, &doc.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Document{}, ErrNotFound
	}
	if err != nil {
		return Document{}, fmt.Errorf("load document: %w", err)
	}
	if parentID.Valid {
		v := parentID.String
		doc.ParentID = &v
	}
	if deletedAt.Valid {
		v := deletedAt.String
		doc.DeletedAt = &v
	}
	doc.IsRoot = isRoot == 1
	return doc, nil
}

func listActiveSiblingIDsExcluding(ctx context.Context, tx *sql.Tx, workspaceID, parentID, excludeID string) ([]string, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT id FROM documents
		 WHERE workspace_id = ? AND parent_id = ? AND id != ? AND deleted_at IS NULL
		 ORDER BY position ASC, created_at ASC, id ASC`,
		workspaceID, parentID, excludeID,
	)
	if err != nil {
		return nil, fmt.Errorf("list siblings: %w", err)
	}
	defer rows.Close()

	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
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

func buildFTSQuery(raw string) string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '_'
	})
	if len(fields) == 0 {
		return ""
	}
	parts := make([]string, 0, len(fields))
	for _, f := range fields {
		if f == "" {
			continue
		}
		parts = append(parts, `"`+f+`"*`)
	}
	return strings.Join(parts, " ")
}
