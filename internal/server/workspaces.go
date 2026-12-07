package server

import (
	"errors"
	"net/http"

	"kibinotes/internal/workspaces"

	"github.com/labstack/echo/v4"
)

func (a *App) handleListWorkspaces(c echo.Context) error {
	user := currentUser(c)
	items, err := a.workspaces.List(c.Request().Context(), user.ID)
	if err != nil {
		return err
	}
	if key := currentAPIKey(c); key != nil && !key.AllWorkspaces {
		filtered := make([]workspaces.Workspace, 0, len(items))
		for _, ws := range items {
			if key.CanAccessWorkspace(ws.ID) {
				filtered = append(filtered, ws)
			}
		}
		items = filtered
	}
	return c.JSON(http.StatusOK, map[string]any{"workspaces": items})
}

func (a *App) handleCreateWorkspace(c echo.Context) error {
	if key := currentAPIKey(c); key != nil && !key.AllWorkspaces {
		return echo.NewHTTPError(http.StatusForbidden, "API key scoped to specific workspaces cannot create workspaces")
	}
	var input struct {
		Name string `json:"name"`
	}
	if err := c.Bind(&input); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	user := currentUser(c)
	ws, err := a.workspaces.Create(c.Request().Context(), user.ID, input.Name)
	if err != nil {
		if errors.Is(err, workspaces.ErrInvalidName) {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		return err
	}
	return c.JSON(http.StatusCreated, ws)
}

func (a *App) handleRenameWorkspace(c echo.Context) error {
	var input struct {
		Name  *string `json:"name"`
		Icon  *string `json:"icon"`
		Color *string `json:"color"`
	}
	if err := c.Bind(&input); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	user := currentUser(c)
	ws, err := a.workspaces.Update(c.Request().Context(), user.ID, c.Param("workspaceId"), workspaces.UpdateInput{
		Name:  input.Name,
		Icon:  input.Icon,
		Color: input.Color,
	})
	if err != nil {
		switch {
		case errors.Is(err, workspaces.ErrInvalidName), errors.Is(err, workspaces.ErrInvalidInput):
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		case errors.Is(err, workspaces.ErrNotFound):
			return echo.NewHTTPError(http.StatusNotFound, err.Error())
		default:
			return err
		}
	}
	return c.JSON(http.StatusOK, ws)
}

func (a *App) handleDeleteWorkspace(c echo.Context) error {
	user := currentUser(c)
	err := a.workspaces.Delete(c.Request().Context(), user.ID, c.Param("workspaceId"))
	if err != nil {
		switch {
		case errors.Is(err, workspaces.ErrNotFound):
			return echo.NewHTTPError(http.StatusNotFound, err.Error())
		case errors.Is(err, workspaces.ErrLastWorkspace):
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		default:
			return err
		}
	}
	return c.NoContent(http.StatusNoContent)
}
