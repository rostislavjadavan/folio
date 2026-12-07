package server

import (
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"

	"kibinotes/web"

	"github.com/labstack/echo/v4"
)

func (a *App) registerFrontend() {
	if viteURL := os.Getenv("VITE_DEV_URL"); viteURL != "" {
		slog.Info("proxying frontend to Vite", "url", viteURL)
		a.echo.Any("/*", viteProxy(viteURL))
		return
	}
	staticFS, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		panic(err)
	}
	a.echo.GET("/static/app/*", staticHandler(staticFS))
	a.echo.Any("/*", indexHandler(staticFS))
}

func staticHandler(staticFS fs.FS) echo.HandlerFunc {
	server := http.FileServer(http.FS(staticFS))
	return func(c echo.Context) error {
		if isAPI(c.Request().URL.Path) {
			return echo.ErrNotFound
		}
		c.Request().URL.Path = "/" + strings.TrimPrefix(c.Param("*"), "/")
		server.ServeHTTP(c.Response(), c.Request())
		return nil
	}
}

func indexHandler(staticFS fs.FS) echo.HandlerFunc {
	return func(c echo.Context) error {
		if isAPI(c.Request().URL.Path) {
			return echo.ErrNotFound
		}
		content, err := fs.ReadFile(staticFS, "index.html")
		if err != nil {
			return echo.ErrNotFound
		}
		return c.HTMLBlob(http.StatusOK, content)
	}
}

func viteProxy(rawURL string) echo.HandlerFunc {
	target, err := url.Parse(rawURL)
	if err != nil {
		panic(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	return func(c echo.Context) error {
		if isAPI(c.Request().URL.Path) {
			return echo.ErrNotFound
		}
		req := c.Request()
		req.URL.Host, req.URL.Scheme, req.Host = target.Host, target.Scheme, target.Host
		proxy.ServeHTTP(c.Response(), req)
		return nil
	}
}

func isAPI(path string) bool {
	return path == "/api" || strings.HasPrefix(path, "/api/") || path == "/mcp" || strings.HasPrefix(path, "/mcp/")
}
