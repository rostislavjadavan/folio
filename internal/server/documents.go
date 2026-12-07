package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"kibinotes/internal/blocks"
	"kibinotes/internal/documents"

	"github.com/labstack/echo/v4"
)

func mapDocumentError(err error) error {
	switch {
	case errors.Is(err, documents.ErrWorkspaceNotFound),
		errors.Is(err, documents.ErrNotFound),
		errors.Is(err, documents.ErrBlockNotFound):
		return echo.NewHTTPError(http.StatusNotFound, err.Error())
	case errors.Is(err, documents.ErrParentNotFound),
		errors.Is(err, documents.ErrRootImmutable),
		errors.Is(err, documents.ErrCycle),
		errors.Is(err, documents.ErrInvalidInput),
		errors.Is(err, documents.ErrInTrash):
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	default:
		return err
	}
}

func (a *App) handleListDocuments(c echo.Context) error {
	user := currentUser(c)
	items, err := a.documents.ListTree(c.Request().Context(), user.ID, c.Param("workspaceId"))
	if err != nil {
		return mapDocumentError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"documents": items})
}

func (a *App) handleCreateDocument(c echo.Context) error {
	var input struct {
		ParentID    string          `json:"parentId"`
		Title       string          `json:"title"`
		Icon        string          `json:"icon"`
		ContentJSON string          `json:"contentJson"`
		Blocks      json.RawMessage `json:"blocks"`
		ContentText *string         `json:"contentText"`
	}
	if err := c.Bind(&input); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	contentJSON := input.ContentJSON
	if trimmed := bytes.TrimSpace(input.Blocks); len(trimmed) > 0 && string(trimmed) != "null" {
		contentJSON = string(trimmed)
	}

	user := currentUser(c)
	doc, err := a.documents.CreateWithInput(c.Request().Context(), user.ID, c.Param("workspaceId"), documents.CreateInput{
		ParentID:    input.ParentID,
		Title:       input.Title,
		Icon:        input.Icon,
		ContentJSON: contentJSON,
		ContentText: input.ContentText,
	})
	if err != nil {
		return mapDocumentError(err)
	}
	return c.JSON(http.StatusCreated, doc)
}

func (a *App) handleGetDocument(c echo.Context) error {
	user := currentUser(c)
	doc, err := a.documents.Get(c.Request().Context(), user.ID, c.Param("workspaceId"), c.Param("docId"))
	if err != nil {
		return mapDocumentError(err)
	}
	return c.JSON(http.StatusOK, doc)
}

func (a *App) handleUpdateDocument(c echo.Context) error {
	var input struct {
		Title       *string         `json:"title"`
		Icon        *string         `json:"icon"`
		ContentJSON *string         `json:"contentJson"`
		Blocks      json.RawMessage `json:"blocks"`
		ContentText *string         `json:"contentText"`
	}
	if err := c.Bind(&input); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	contentJSON := input.ContentJSON
	if trimmed := bytes.TrimSpace(input.Blocks); len(trimmed) > 0 && string(trimmed) != "null" {
		s := string(trimmed)
		contentJSON = &s
	}

	user := currentUser(c)
	doc, err := a.documents.Update(c.Request().Context(), user.ID, c.Param("workspaceId"), c.Param("docId"), documents.UpdateInput{
		Title:       input.Title,
		Icon:        input.Icon,
		ContentJSON: contentJSON,
		ContentText: input.ContentText,
	})
	if err != nil {
		return mapDocumentError(err)
	}
	return c.JSON(http.StatusOK, doc)
}

func (a *App) handleMutateDocumentBlocks(c echo.Context) error {
	var mutation blocks.Mutation
	if err := c.Bind(&mutation); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	user := currentUser(c)
	doc, err := a.documents.MutateBlocks(c.Request().Context(), user.ID, c.Param("workspaceId"), c.Param("docId"), mutation)
	if err != nil {
		return mapDocumentError(err)
	}
	return c.JSON(http.StatusOK, doc)
}

func (a *App) handleMoveDocument(c echo.Context) error {
	var input struct {
		ParentID string `json:"parentId"`
		Position int    `json:"position"`
	}
	if err := c.Bind(&input); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	user := currentUser(c)
	if err := a.documents.Move(c.Request().Context(), user.ID, c.Param("workspaceId"), c.Param("docId"), input.ParentID, input.Position); err != nil {
		return mapDocumentError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (a *App) handleDeleteDocument(c echo.Context) error {
	user := currentUser(c)
	if err := a.documents.Delete(c.Request().Context(), user.ID, c.Param("workspaceId"), c.Param("docId")); err != nil {
		return mapDocumentError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (a *App) handleSearchDocuments(c echo.Context) error {
	user := currentUser(c)
	results, err := a.documents.Search(c.Request().Context(), user.ID, c.Param("workspaceId"), c.QueryParam("q"))
	if err != nil {
		return mapDocumentError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"results": results})
}

func (a *App) handleListTrash(c echo.Context) error {
	user := currentUser(c)
	items, err := a.documents.ListTrash(c.Request().Context(), user.ID, c.Param("workspaceId"))
	if err != nil {
		return mapDocumentError(err)
	}
	return c.JSON(http.StatusOK, map[string]any{"documents": items})
}

func (a *App) handleRestoreDocument(c echo.Context) error {
	user := currentUser(c)
	doc, err := a.documents.Restore(c.Request().Context(), user.ID, c.Param("workspaceId"), c.Param("docId"))
	if err != nil {
		return mapDocumentError(err)
	}
	return c.JSON(http.StatusOK, doc)
}

func (a *App) handlePermanentDeleteDocument(c echo.Context) error {
	user := currentUser(c)
	if err := a.documents.PermanentDelete(c.Request().Context(), user.ID, c.Param("workspaceId"), c.Param("docId")); err != nil {
		return mapDocumentError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (a *App) handleEmptyTrash(c echo.Context) error {
	user := currentUser(c)
	if err := a.documents.EmptyTrash(c.Request().Context(), user.ID, c.Param("workspaceId")); err != nil {
		return mapDocumentError(err)
	}
	return c.NoContent(http.StatusNoContent)
}
