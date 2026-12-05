package server

import (
	"log/slog"
	"net/http"
	"time"

	"folio/internal/auth"
	"folio/internal/documents"
	"folio/internal/workspaces"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

const (
	sessionCookieName = "folio_session"
	userContextKey    = "auth_user"
)

type Options struct {
	CookieSecure bool
}

type App struct {
	echo         *echo.Echo
	auth         *auth.Service
	workspaces   *workspaces.Repository
	documents    *documents.Repository
	cookieSecure bool
}

func New(
	authSvc *auth.Service,
	workspaceRepo *workspaces.Repository,
	docRepo *documents.Repository,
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
		echo:         e,
		auth:         authSvc,
		workspaces:   workspaceRepo,
		documents:    docRepo,
		cookieSecure: opts.CookieSecure,
	}
	app.registerAPI()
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

func (a *App) registerAPI() {
	api := a.echo.Group("/api")
	api.GET("/health", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	api.POST("/auth/signup", a.handleSignup)
	api.POST("/auth/login", a.handleLogin)
	api.POST("/auth/logout", a.handleLogout)

	authed := api.Group("", a.requireAuth)
	authed.GET("/auth/me", a.handleMe)
	authed.DELETE("/auth/me", a.handleDeleteAccount)

	authed.GET("/workspaces", a.handleListWorkspaces)
	authed.POST("/workspaces", a.handleCreateWorkspace)
	authed.PATCH("/workspaces/:workspaceId", a.handleRenameWorkspace)
	authed.DELETE("/workspaces/:workspaceId", a.handleDeleteWorkspace)

	authed.GET("/workspaces/:workspaceId/documents", a.handleListDocuments)
	authed.POST("/workspaces/:workspaceId/documents", a.handleCreateDocument)
	authed.GET("/workspaces/:workspaceId/documents/:docId", a.handleGetDocument)
	authed.PATCH("/workspaces/:workspaceId/documents/:docId", a.handleUpdateDocument)
	authed.POST("/workspaces/:workspaceId/documents/:docId/move", a.handleMoveDocument)
	authed.DELETE("/workspaces/:workspaceId/documents/:docId", a.handleDeleteDocument)
	authed.GET("/workspaces/:workspaceId/search", a.handleSearchDocuments)

	authed.GET("/workspaces/:workspaceId/trash", a.handleListTrash)
	authed.POST("/workspaces/:workspaceId/trash/:docId/restore", a.handleRestoreDocument)
	authed.DELETE("/workspaces/:workspaceId/trash/:docId", a.handlePermanentDeleteDocument)
	authed.DELETE("/workspaces/:workspaceId/trash", a.handleEmptyTrash)
}

func (a *App) requireAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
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

func currentUser(c echo.Context) auth.User {
	user, _ := c.Get(userContextKey).(auth.User)
	return user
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
