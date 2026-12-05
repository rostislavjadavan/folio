# HTTP API Specification

All JSON endpoints live under `/api`. Authenticated endpoints require a valid `folio_session` `HttpOnly` cookie and return `401 Unauthorized` otherwise. All workspace, document, search, and Trash endpoints enforce ownership by the authenticated user.

---

## Health & Auth

| Method & Path | Request Body | Response / Notes |
|---|---|---|
| `GET /api/health` | — | `200` `{"status":"ok"}` (public) |
| `POST /api/auth/signup` | `{ username, password }` | `201` Creates user + default `Personal` workspace + `Home` root doc, sets session cookie, returns `{ user, defaultWorkspaceId, defaultDocumentId }` |
| `POST /api/auth/login` | `{ username, password }` | `200` Sets session cookie, returns `{ user }` |
| `POST /api/auth/logout` | — | `204` Deletes session row and clears cookie |
| `GET /api/auth/me` | — | `200` `{ user }` |
| `DELETE /api/auth/me` | — | `204` Deletes user, all owned workspaces, documents, FTS entries, and sessions; clears cookie |

---

## Workspaces

| Method & Path | Request Body | Response / Notes |
|---|---|---|
| `GET /api/workspaces` | — | `200` `{ workspaces: [{ id, ownerId, name, icon, color, rootDocumentId, createdAt, updatedAt }] }` |
| `POST /api/workspaces` | `{ name }` | `201` Creates workspace + root document transactionally |
| `PATCH /api/workspaces/:workspaceId` | `{ name?, icon?, color? }` | `200` Updates workspace name (1–80 chars), icon (`[a-zA-Z0-9_:-]{0,96}`), or color (`""`, `none`, `default`, `slate`, `red`, `orange`, `amber`, `green`, `teal`, `blue`, `indigo`, `purple`, `pink`) |
| `DELETE /api/workspaces/:workspaceId` | — | `204` Deletes workspace & FTS entries (`400` if last remaining workspace) |

---

## Documents & Search

| Method & Path | Request Body / Query | Response / Notes |
|---|---|---|
| `GET /api/workspaces/:workspaceId/documents` | — | `200` `{ documents: [{ id, workspaceId, parentId, isRoot, title, icon, position, updatedAt }] }` — active documents only, ordered for tree rendering |
| `POST /api/workspaces/:workspaceId/documents` | `{ parentId, title? }` | `201` Creates active child document appended under `parentId` (`400` if `parentId` missing or trashed) |
| `GET /api/workspaces/:workspaceId/documents/:docId` | — | `200` Full active document including `contentJson`, `contentText`, `icon` (`404` if missing or in Trash) |
| `PATCH /api/workspaces/:workspaceId/documents/:docId` | `{ title?, icon?, contentJson?, contentText? }` | `200` Autosave / icon update (`400` if invalid JSON, invalid icon, or in Trash) |
| `POST /api/workspaces/:workspaceId/documents/:docId/move` | `{ parentId, position }` | `204` Transactional reparent/reorder (`400` on root doc, trashed doc, or cycle into self/descendant) |
| `DELETE /api/workspaces/:workspaceId/documents/:docId` | — | `204` Soft-deletes non-root document and active subtree into Trash & removes from FTS5 (`400` if `is_root = 1`) |
| `GET /api/workspaces/:workspaceId/search?q=...` | `q` query param | `200` `{ results: [{ id, parentId, title, icon, snippet }] }` — BM25-ranked FTS5 search over active documents |

---

## Trash

| Method & Path | Request Body | Response / Notes |
|---|---|---|
| `GET /api/workspaces/:workspaceId/trash` | — | `200` Purges >30-day expired items and returns `{ documents: [{ id, workspaceId, parentId, title, icon, deletedAt, expiresAt, descendantCount }] }` |
| `POST /api/workspaces/:workspaceId/trash/:docId/restore` | — | `200` Restores document and trashed descendants (reparenting to workspace root if original parent is trashed) and re-indexes FTS5 |
| `DELETE /api/workspaces/:workspaceId/trash/:docId` | — | `204` Permanently deletes trashed document and its subtree |
| `DELETE /api/workspaces/:workspaceId/trash` | — | `204` Permanently empties all trashed documents in the workspace |
