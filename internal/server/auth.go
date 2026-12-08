package server

import (
	"errors"
	"net/http"

	"kibinotes/internal/auth"

	"github.com/labstack/echo/v4"
)

func (a *App) handleAuthConfig(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]any{
		"allowSignup": !a.disableSignup,
	})
}

func (a *App) handleSignup(c echo.Context) error {
	if a.disableSignup {
		return echo.NewHTTPError(http.StatusForbidden, "sign-ups are disabled")
	}
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.Bind(&input); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	res, err := a.auth.Signup(c.Request().Context(), input.Username, input.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidUsername), errors.Is(err, auth.ErrInvalidPassword):
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		case errors.Is(err, auth.ErrUsernameTaken):
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		default:
			return err
		}
	}

	a.setSessionCookie(c, res.SessionToken, res.ExpiresAt)
	return c.JSON(http.StatusCreated, map[string]any{
		"user":               res.User,
		"defaultWorkspaceId": res.DefaultWorkspaceID,
		"defaultDocumentId":  res.DefaultDocumentID,
	})
}

func (a *App) handleLogin(c echo.Context) error {
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.Bind(&input); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	res, err := a.auth.Login(c.Request().Context(), input.Username, input.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			return echo.NewHTTPError(http.StatusUnauthorized, err.Error())
		}
		return err
	}

	a.setSessionCookie(c, res.SessionToken, res.ExpiresAt)
	return c.JSON(http.StatusOK, map[string]any{
		"user": res.User,
	})
}

func (a *App) handleLogout(c echo.Context) error {
	if cookie, err := c.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
		_ = a.auth.Logout(c.Request().Context(), cookie.Value)
	}
	a.clearSessionCookie(c)
	return c.NoContent(http.StatusNoContent)
}

func (a *App) handleMe(c echo.Context) error {
	resp := map[string]any{
		"user": currentUser(c),
	}
	if key := currentAPIKey(c); key != nil {
		resp["apiKey"] = key
	}
	return c.JSON(http.StatusOK, resp)
}

func (a *App) handleUpdatePassword(c echo.Context) error {
	var input struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := c.Bind(&input); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	user := currentUser(c)
	res, err := a.auth.UpdatePassword(c.Request().Context(), user.ID, input.CurrentPassword, input.NewPassword)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrIncorrectPassword),
			errors.Is(err, auth.ErrInvalidPassword),
			errors.Is(err, auth.ErrPasswordUnchanged):
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		case errors.Is(err, auth.ErrUnauthenticated):
			return echo.NewHTTPError(http.StatusUnauthorized, err.Error())
		default:
			return err
		}
	}

	a.setSessionCookie(c, res.SessionToken, res.ExpiresAt)
	return c.NoContent(http.StatusNoContent)
}

func (a *App) handleDeleteAccount(c echo.Context) error {
	user := currentUser(c)
	if err := a.auth.DeleteAccount(c.Request().Context(), user.ID); err != nil {
		return err
	}
	a.clearSessionCookie(c)
	return c.NoContent(http.StatusNoContent)
}
