package server

import (
	"errors"
	"net/http"

	"kibinotes/internal/apikeys"
	"kibinotes/internal/blocks"

	"github.com/labstack/echo/v4"
)

func (a *App) handleListAPIKeys(c echo.Context) error {
	user := currentUser(c)
	items, err := a.apiKeys.List(c.Request().Context(), user.ID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"keys": items})
}

func (a *App) handleCreateAPIKey(c echo.Context) error {
	var input struct {
		Name          string   `json:"name"`
		AllowAPI      bool     `json:"allowApi"`
		AllowMCP      bool     `json:"allowMcp"`
		Permission    string   `json:"permission"`
		AllWorkspaces bool     `json:"allWorkspaces"`
		WorkspaceIDs  []string `json:"workspaceIds"`
	}
	if err := c.Bind(&input); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	user := currentUser(c)
	res, err := a.apiKeys.Create(c.Request().Context(), user.ID, apikeys.CreateInput{
		Name:          input.Name,
		AllowAPI:      input.AllowAPI,
		AllowMCP:      input.AllowMCP,
		Permission:    input.Permission,
		AllWorkspaces: input.AllWorkspaces,
		WorkspaceIDs:  input.WorkspaceIDs,
	})
	if err != nil {
		switch {
		case errors.Is(err, apikeys.ErrInvalidInput), errors.Is(err, apikeys.ErrInvalidWorkspace):
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		default:
			return err
		}
	}
	return c.JSON(http.StatusCreated, res)
}

func (a *App) handleDeleteAPIKey(c echo.Context) error {
	user := currentUser(c)
	if err := a.apiKeys.Delete(c.Request().Context(), user.ID, c.Param("keyId")); err != nil {
		if errors.Is(err, apikeys.ErrNotFound) {
			return echo.NewHTTPError(http.StatusNotFound, err.Error())
		}
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (a *App) handleGetBlockSchema(c echo.Context) error {
	return c.JSON(http.StatusOK, blocks.SchemaDocument())
}
