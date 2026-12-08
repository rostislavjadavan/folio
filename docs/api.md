# HTTP API & MCP Specification

All JSON endpoints live under `/api`, and the Streamable HTTP MCP server lives at `/mcp`.

## Authentication & Scoping

- **Browser session (`kibinotes_session` cookie):** Grants full access to all `/api/*` endpoints owned by the user, including account deletion and API/MCP key management.
- **Bearer API keys (`Authorization: Bearer kbn_...`):**
  - Stored as SHA-256 hashes in `api_keys`; plaintext secret is shown once at creation time.
  - **Service scope:** Each key allows `allowApi` (REST `/api/*`), `allowMcp` (MCP `/mcp`), or both. Using a key on a disallowed surface returns `403 Forbidden`.
  - **Permission level:** `read` (read-only; mutating methods return `403`) or `write` (read & write).
  - **Workspace scope:** `allWorkspaces: true` grants dynamic access to all current **and future** workspaces owned by the user; `allWorkspaces: false` restricts access strictly to `workspaceIds` (unscoped workspace calls return `403`, and `GET /api/workspaces` filters to scoped workspaces).
  - **Session-only endpoints:** Key management (`/api/keys*`), password changes (`PATCH /api/auth/password`), and full account deletion (`DELETE /api/auth/me`) require a browser session cookie and reject Bearer keys with `403`.

---

## Health & Auth

| Method & Path | Request Body | Response / Notes |
|---|---|---|
| `GET /api/health` | — | `200` `{"status":"ok"}` (public) |
| `GET /api/auth/config` | — | `200` `{"allowSignup":true|false}` (public) |
| `POST /api/auth/signup` | `{ username, password }` | `201` Creates user + default `Personal` workspace + `Home` root doc, sets session cookie, returns `{ user, defaultWorkspaceId, defaultDocumentId }` (`403` when `ALLOW_SIGNUP=false`) |
| `POST /api/auth/login` | `{ username, password }` | `200` Sets session cookie, returns `{ user }` |
| `POST /api/auth/logout` | — | `204` Deletes session row and clears cookie |
| `GET /api/auth/me` | — | `200` `{ user, apiKey? }` (`apiKey` included when authenticated with a Bearer key) |
| `PATCH /api/auth/password` | `{ currentPassword, newPassword }` | `204` Session-only. Verifies current password, updates bcrypt hash (8–72 chars, must differ), revokes all other sessions, and sets a rotated session cookie (`400` on invalid/incorrect/unchanged password) |
| `DELETE /api/auth/me` | — | `204` Session-only. Deletes user, all owned workspaces, API keys, documents, FTS entries, and sessions; clears cookie |
| `GET /api/schema/blocks` | — | `200` Canonical JSON Schema (`kibinotes://schema/blocks`) and examples for kibinotes' BlockNote `Block[]` JSON format |

---

## API & MCP Keys (Session-only)

| Method & Path | Request Body | Response / Notes |
|---|---|---|
| `GET /api/keys` | — | `200` `{ keys: [{ id, name, keyPrefix, allowApi, allowMcp, permission, allWorkspaces, workspaceIds, lastUsedAt?, createdAt }] }` |
| `POST /api/keys` | `{ name, allowApi, allowMcp, permission, allWorkspaces, workspaceIds? }` | `201` `{ key, secret }` — returns full `kbn_...` secret once |
| `DELETE /api/keys/:keyId` | — | `204` Immediately revokes and deletes the key |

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
| `POST /api/workspaces/:workspaceId/documents` | `{ parentId, title?, icon?, blocks?, contentJson?, contentText? }` | `201` Creates active child document appended under `parentId` (`400` if `parentId` missing/trashed or invalid blocks). Auto-assigns missing block IDs and auto-extracts `contentText` when omitted |
| `GET /api/workspaces/:workspaceId/documents/:docId` | — | `200` Full active document including `contentJson`, `contentText`, `icon` (`404` if missing or in Trash) |
| `PATCH /api/workspaces/:workspaceId/documents/:docId` | `{ title?, icon?, blocks?, contentJson?, contentText? }` | `200` Autosave / update (`400` if invalid blocks JSON, invalid icon, or in Trash). Auto-assigns missing block IDs and auto-extracts `contentText` when omitted |
| `POST /api/workspaces/:workspaceId/documents/:docId/blocks` | `{ action, blocks?, block?, blockId?, parentBlockId?, placement? }` | `200` Surgical block edit (`action`: `append`, `insert` with `placement` `before`/`after`/`inside`, `update`, `delete`). Preserves untouched blocks and custom elements; auto-updates `contentText` and FTS5 (`404` if `blockId` not found) |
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

---

## MCP Server (Streamable HTTP)

- **Endpoint:** `POST /mcp` (`GET /mcp` returns `405`, `DELETE /mcp` returns `204`).
- **Auth:** `Authorization: Bearer kbn_...` required; key must have `allowMcp = true` (`401` if invalid, `403` if MCP not enabled).
- **Protocol:** JSON-RPC 2.0 Streamable HTTP supporting protocol versions `2025-06-18`, `2025-03-26`, and `2024-11-05` (`initialize`, `notifications/initialized`, `ping`, `resources/list`, `resources/read`, `tools/list`, `tools/call`).
- **Resources:**
  - `kibinotes://schema/blocks` — Canonical JSON Schema and examples for kibinotes' BlockNote `Block[]` JSON format (including `pageLink` inline pills and custom blocks).
- **Tools (dynamically filtered by key `permission` and enforced per-workspace):**
  - **Read tools (`read` & `write` keys):** `get_block_schema`, `list_workspaces`, `list_documents`, `search_documents`, `get_document` (returns parsed `blocks` JSON array with stable block `id`s), `list_trash`.
  - **Write tools (`write` keys only):** `create_document`, `update_document`, `mutate_blocks` (`append` / `insert` / `update` / `delete` by `blockId`), `move_document`, `delete_document`, `restore_document`.
