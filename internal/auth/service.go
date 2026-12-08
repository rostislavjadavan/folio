package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidUsername    = errors.New("username must be 3-32 characters using letters, numbers, hyphens, or underscores")
	ErrInvalidPassword    = errors.New("password must be between 8 and 72 characters")
	ErrUsernameTaken      = errors.New("username is already taken")
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrIncorrectPassword  = errors.New("current password is incorrect")
	ErrPasswordUnchanged  = errors.New("new password must be different from current password")
	ErrUnauthenticated    = errors.New("authentication required")
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,32}$`)

const sessionTTL = 30 * 24 * time.Hour

const welcomeContentJSON = `[{"type":"heading","props":{"level":2},"content":[{"type":"text","text":"Welcome to kibinotes","styles":{}}]},{"type":"paragraph","content":[{"type":"text","text":"Use the left sidebar to organize documents into a nested tree, drag pages to reorder or nest them, and press ","styles":{}},{"type":"text","text":"Cmd/Ctrl + K","styles":{"code":true}},{"type":"text","text":" to search.","styles":{}}]},{"type":"paragraph","content":[{"type":"text","text":"Type ","styles":{}},{"type":"text","text":"/","styles":{"code":true}},{"type":"text","text":" anywhere in the editor to insert headings, lists, checklists, quotes, tables, or code blocks.","styles":{}}]}]`
const welcomeContentText = "Welcome to kibinotes Use the left sidebar to organize documents into a nested tree, drag pages to reorder or nest them, and press Cmd/Ctrl + K to search. Type / anywhere in the editor to insert headings, lists, checklists, quotes, tables, or code blocks."

type User struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	CreatedAt string `json:"createdAt"`
}

type SignupResult struct {
	User               User
	SessionToken       string
	ExpiresAt          time.Time
	DefaultWorkspaceID string
	DefaultDocumentID  string
}

type LoginResult struct {
	User         User
	SessionToken string
	ExpiresAt    time.Time
}

type SessionResult struct {
	SessionToken string
	ExpiresAt    time.Time
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) Signup(ctx context.Context, username, password string) (SignupResult, error) {
	username = strings.TrimSpace(username)
	if !usernamePattern.MatchString(username) {
		return SignupResult{}, ErrInvalidUsername
	}
	if len(password) < 8 || len(password) > 72 {
		return SignupResult{}, ErrInvalidPassword
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return SignupResult{}, fmt.Errorf("hash password: %w", err)
	}

	rawToken, tokenHash, err := generateSessionToken()
	if err != nil {
		return SignupResult{}, fmt.Errorf("generate session token: %w", err)
	}

	userID := uuid.NewString()
	workspaceID := uuid.NewString()
	rootDocID := uuid.NewString()
	now := time.Now().UTC()
	expiresAt := now.Add(sessionTTL)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SignupResult{}, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO users (id, username, password_hash) VALUES (?, ?, ?)`,
		userID, username, string(hash),
	); err != nil {
		if isUniqueConstraintError(err) {
			return SignupResult{}, ErrUsernameTaken
		}
		return SignupResult{}, fmt.Errorf("insert user: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO workspaces (id, owner_id, name) VALUES (?, ?, ?)`,
		workspaceID, userID, "Personal",
	); err != nil {
		return SignupResult{}, fmt.Errorf("create default workspace: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO documents (id, workspace_id, parent_id, is_root, title, content_json, content_text, position)
		 VALUES (?, ?, NULL, 1, ?, ?, ?, 0)`,
		rootDocID, workspaceID, "Home", welcomeContentJSON, welcomeContentText,
	); err != nil {
		return SignupResult{}, fmt.Errorf("create default root document: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		tokenHash, userID, expiresAt.Format(time.RFC3339),
	); err != nil {
		return SignupResult{}, fmt.Errorf("create session: %w", err)
	}

	var user User
	if err := tx.QueryRowContext(
		ctx,
		`SELECT id, username, created_at FROM users WHERE id = ?`,
		userID,
	).Scan(&user.ID, &user.Username, &user.CreatedAt); err != nil {
		return SignupResult{}, fmt.Errorf("load created user: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return SignupResult{}, err
	}

	return SignupResult{
		User:               user,
		SessionToken:       rawToken,
		ExpiresAt:          expiresAt,
		DefaultWorkspaceID: workspaceID,
		DefaultDocumentID:  rootDocID,
	}, nil
}

func (s *Service) Login(ctx context.Context, username, password string) (LoginResult, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return LoginResult{}, ErrInvalidCredentials
	}

	var user User
	var passwordHash string
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, username, password_hash, created_at FROM users WHERE username = ?`,
		username,
	).Scan(&user.ID, &user.Username, &passwordHash, &user.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return LoginResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, fmt.Errorf("lookup user: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)); err != nil {
		return LoginResult{}, ErrInvalidCredentials
	}

	rawToken, tokenHash, err := generateSessionToken()
	if err != nil {
		return LoginResult{}, fmt.Errorf("generate session token: %w", err)
	}

	expiresAt := time.Now().UTC().Add(sessionTTL)
	if _, err := s.db.ExecContext(
		ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		tokenHash, user.ID, expiresAt.Format(time.RFC3339),
	); err != nil {
		return LoginResult{}, fmt.Errorf("create session: %w", err)
	}

	return LoginResult{
		User:         user,
		SessionToken: rawToken,
		ExpiresAt:    expiresAt,
	}, nil
}

func (s *Service) Authenticate(ctx context.Context, rawToken string) (User, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return User{}, ErrUnauthenticated
	}

	tokenHash := hashToken(rawToken)
	var user User
	var expiresRaw string
	err := s.db.QueryRowContext(
		ctx,
		`SELECT u.id, u.username, u.created_at, s.expires_at
		 FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = ?`,
		tokenHash,
	).Scan(&user.ID, &user.Username, &user.CreatedAt, &expiresRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUnauthenticated
	}
	if err != nil {
		return User{}, fmt.Errorf("authenticate session: %w", err)
	}

	expiresAt, err := time.Parse(time.RFC3339, expiresRaw)
	if err != nil || time.Now().UTC().After(expiresAt) {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
		return User{}, ErrUnauthenticated
	}

	return user, nil
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(rawToken))
	return err
}

func (s *Service) UpdatePassword(ctx context.Context, userID, currentPassword, newPassword string) (SessionResult, error) {
	if currentPassword == "" {
		return SessionResult{}, ErrIncorrectPassword
	}
	if len(newPassword) < 8 || len(newPassword) > 72 {
		return SessionResult{}, ErrInvalidPassword
	}

	var passwordHash string
	err := s.db.QueryRowContext(
		ctx,
		`SELECT password_hash FROM users WHERE id = ?`,
		userID,
	).Scan(&passwordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return SessionResult{}, ErrUnauthenticated
	}
	if err != nil {
		return SessionResult{}, fmt.Errorf("lookup user password: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(currentPassword)); err != nil {
		return SessionResult{}, ErrIncorrectPassword
	}
	if newPassword == currentPassword {
		return SessionResult{}, ErrPasswordUnchanged
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return SessionResult{}, fmt.Errorf("hash password: %w", err)
	}

	rawToken, tokenHash, err := generateSessionToken()
	if err != nil {
		return SessionResult{}, fmt.Errorf("generate session token: %w", err)
	}
	expiresAt := time.Now().UTC().Add(sessionTTL)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SessionResult{}, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(
		ctx,
		`UPDATE users SET password_hash = ? WHERE id = ?`,
		string(newHash), userID,
	)
	if err != nil {
		return SessionResult{}, fmt.Errorf("update password: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return SessionResult{}, ErrUnauthenticated
	}

	// Revoke all existing sessions and issue a fresh session for the current browser.
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
		return SessionResult{}, fmt.Errorf("revoke sessions: %w", err)
	}
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		tokenHash, userID, expiresAt.Format(time.RFC3339),
	); err != nil {
		return SessionResult{}, fmt.Errorf("create rotated session: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return SessionResult{}, err
	}

	return SessionResult{
		SessionToken: rawToken,
		ExpiresAt:    expiresAt,
	}, nil
}

func (s *Service) DeleteAccount(ctx context.Context, userID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Explicitly remove FTS5 rows since ON DELETE CASCADE does not fire SQLite triggers.
	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM documents_fts WHERE workspace_id IN (SELECT id FROM workspaces WHERE owner_id = ?)`,
		userID,
	); err != nil {
		return fmt.Errorf("delete user fts entries: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, userID); err != nil {
		return fmt.Errorf("delete user: %w", err)
	}

	return tx.Commit()
}

func generateSessionToken() (raw string, hashed string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, hashToken(raw), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed")
}
