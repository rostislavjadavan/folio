package server

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"kibinotes/internal/apikeys"
	"kibinotes/internal/auth"
	"kibinotes/internal/documents"
	"kibinotes/internal/mcp"
	"kibinotes/internal/workspaces"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

const (
	sessionCookieName = "kibinotes_session"
	userContextKey    = "auth_user"
	apiKeyContextKey  = "auth_api_key"
)

type Options struct {
	CookieSecure  bool
	DisableSignup bool
}

type App struct {
	echo          *echo.Echo
	auth          *auth.Service
	workspaces    *workspaces.Repository
	documents     *documents.Repository
	apiKeys       *apikeys.Repository
	mcp           *mcp.Server
	cookieSecure  bool
	disableSignup bool
}

func New(
	authSvc *auth.Service,
	workspaceRepo *workspaces.Repository,
	docRepo *documents.Repository,
	apiKeysRepo *apikeys.Repository,
	opts Options,
) *App {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.Use(
		middleware.Recover(),
		middleware.RequestID(),
		middleware.BodyLimit("4M"),
		middleware.Logger(),
	)

	app := &App{
		echo:          e,
		auth:          authSvc,
		workspaces:    workspaceRepo,
		documents:     docRepo,
		apiKeys:       apiKeysRepo,
		mcp:           mcp.NewServer(apiKeysRepo, workspaceRepo, docRepo),
		cookieSecure:  opts.CookieSecure,
		disableSignup: opts.DisableSignup,
	}
	app.registerAPI()
	app.registerMCP()
	app.registerFrontend()
	return app
}

func (a *App) Start(address string) error {
	slog.Info("starting web server", "address", address)
	return a.echo.Start(address)
}

func (a *App) Handler() http.Handler {
	return a.echo
}

func (a *App) registerMCP() {
	a.echo.Any("/mcp", echo.WrapHandler(a.mcp))
}

func (a *App) registerAPI() {
	api := a.echo.Group("/api")
	api.GET("/health", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	api.GET("/auth/config", a.handleAuthConfig)
	api.POST("/auth/signup", a.handleSignup)
	api.POST("/auth/login", a.handleLogin)
	api.POST("/auth/logout", a.handleLogout)

	authed := api.Group("", a.requireAuth)
	authed.GET("/auth/me", a.handleMe)
	authed.PATCH("/auth/password", a.handleUpdatePassword, a.requireSession)
	authed.DELETE("/auth/me", a.handleDeleteAccount, a.requireSession)
	authed.GET("/schema/blocks", a.handleGetBlockSchema)

	// API / MCP key management requires browser session authentication.
	authed.GET("/keys", a.handleListAPIKeys, a.requireSession)
	authed.POST("/keys", a.handleCreateAPIKey, a.requireSession)
	authed.DELETE("/keys/:keyId", a.handleDeleteAPIKey, a.requireSession)

	authed.GET("/workspaces", a.handleListWorkspaces)
	authed.POST("/workspaces", a.handleCreateWorkspace, a.requireWrite)

	ws := authed.Group("/workspaces/:workspaceId", a.requireWorkspaceScope)
	ws.PATCH("", a.handleRenameWorkspace, a.requireWrite)
	ws.DELETE("", a.handleDeleteWorkspace, a.requireWrite)

	ws.GET("/documents", a.handleListDocuments)
	ws.POST("/documents", a.handleCreateDocument, a.requireWrite)
	ws.GET("/documents/:docId", a.handleGetDocument)
	ws.PATCH("/documents/:docId", a.handleUpdateDocument, a.requireWrite)
	ws.POST("/documents/:docId/blocks", a.handleMutateDocumentBlocks, a.requireWrite)
	ws.POST("/documents/:docId/move", a.handleMoveDocument, a.requireWrite)
	ws.DELETE("/documents/:docId", a.handleDeleteDocument, a.requireWrite)
	ws.GET("/search", a.handleSearchDocuments)

	ws.GET("/trash", a.handleListTrash)
	ws.POST("/trash/:docId/restore", a.handleRestoreDocument, a.requireWrite)
	ws.DELETE("/trash/:docId", a.handlePermanentDeleteDocument, a.requireWrite)
	ws.DELETE("/trash", a.handleEmptyTrash, a.requireWrite)
}

func (a *App) requireAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		authHeader := strings.TrimSpace(c.Request().Header.Get("Authorization"))
		if authHeader != "" {
			if len(authHeader) < 8 || !strings.EqualFold(authHeader[:7], "Bearer ") {
				return echo.NewHTTPError(http.StatusUnauthorized, "invalid Authorization header")
			}
			token := strings.TrimSpace(authHeader[7:])
			if token == "" {
				return echo.NewHTTPError(http.StatusUnauthorized, "invalid API key")
			}
			authCtx, err := a.apiKeys.Authenticate(c.Request().Context(), token)
			if err != nil {
				return echo.NewHTTPError(http.StatusUnauthorized, "invalid API key")
			}
			if !authCtx.Key.AllowAPI {
				return echo.NewHTTPError(http.StatusForbidden, "API key is not enabled for REST API access")
			}
			keyCopy := authCtx.Key
			c.Set(userContextKey, authCtx.User)
			c.Set(apiKeyContextKey, &keyCopy)
			return next(c)
		}

		cookie, err := c.Cookie(sessionCookieName)
		if err != nil || cookie.Value == "" {
			return echo.NewHTTPError(http.StatusUnauthorized, "authentication required")
		}
		user, err := a.auth.Authenticate(c.Request().Context(), cookie.Value)
		if err != nil {
			a.clearSessionCookie(c)
			return echo.NewHTTPError(http.StatusUnauthorized, "authentication required")
		}
		c.Set(userContextKey, user)
		return next(c)
	}
}

func (a *App) requireSession(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if currentAPIKey(c) != nil {
			return echo.NewHTTPError(http.StatusForbidden, "session authentication required")
		}
		return next(c)
	}
}

func (a *App) requireWrite(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if key := currentAPIKey(c); key != nil && !key.CanWrite() {
			return echo.NewHTTPError(http.StatusForbidden, "API key is read-only")
		}
		return next(c)
	}
}

func (a *App) requireWorkspaceScope(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if key := currentAPIKey(c); key != nil && !key.CanAccessWorkspace(c.Param("workspaceId")) {
			return echo.NewHTTPError(http.StatusForbidden, "API key does not have access to this workspace")
		}
		return next(c)
	}
}

func currentUser(c echo.Context) auth.User {
	user, _ := c.Get(userContextKey).(auth.User)
	return user
}

func currentAPIKey(c echo.Context) *apikeys.APIKey {
	key, _ := c.Get(apiKeyContextKey).(*apikeys.APIKey)
	return key
}

func (a *App) setSessionCookie(c echo.Context, token string, expiresAt time.Time) {
	c.SetCookie(&http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   a.cookieSecure,
	})
}

func (a *App) clearSessionCookie(c echo.Context) {
	c.SetCookie(&http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   a.cookieSecure,
	})
}
