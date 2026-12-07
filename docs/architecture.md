# Architecture & Tech Stack

## 1. Deployment Contract

Bootstrapped from `../mosaic-stack-starter`, Folio keeps a self-contained single-binary architecture:

- **One Go binary** (`./folio`) serving `/api/*` and the embedded React SPA (`web/dist` via `web/embed.go`).
- **One SQLite database** (`./folio.db`, overridable via `DATABASE_PATH`). No CGO or runtime Node dependency.
- **Single-origin development (`make dev`):** Air reloads Go with `VITE_DEV_URL=http://localhost:5173`, and Go reverse-proxies non-`/api/*` requests to Vite so HMR works behind `http://localhost:8080` without CORS.
- **Production static base:** Vite builds with `base: '/static/app/'`, served by Go under `/static/app/*`, with all other non-API routes returning `index.html` for SPA client-side routing.

### Runtime Configuration

| Env Variable | Default | Purpose |
|---|---|---|
| `APP_ADDRESS` | `:8080` | HTTP listen address (e.g. `:8080` or `<tailscale-ip>:8080`) |
| `DATABASE_PATH` | `./folio.db` | SQLite database file path |
| `COOKIE_SECURE` | `false` | Set `true` when serving behind HTTPS |

---

## 2. Backend (`cmd/`, `internal/`)

- **Language & HTTP:** Go 1.25+ and [Echo v4](https://echo.labstack.com/) (`Recover`, `RequestID`, `BodyLimit("4M")`, `Logger`).
- **Database driver:** Pure-Go `modernc.org/sqlite` with `PRAGMA foreign_keys = ON`, `PRAGMA busy_timeout = 5000`, `PRAGMA journal_mode = WAL` (for file DBs), and a single open connection.
- **Packages:**
  - `cmd/folio/main.go` — Composition root: loads config, opens SQLite, runs migrations, starts the background 30-day Trash purge ticker (runs on startup + every 6 hours), wires repositories/services, and starts Echo.
  - `internal/config` — Environment config loader and validation.
  - `internal/db` — SQLite connection setup and ordered, immutable startup migrations (`schema_migrations`).
  - `internal/auth` — User registration (with atomic default workspace + root doc provisioning), bcrypt password hashing, SHA-256 hashed SQLite sessions, authentication, logout, and full account deletion.
  - `internal/workspaces` — Owner-scoped workspace CRUD, transactional root-doc creation, icon/color validation, and last-workspace delete guard.
  - `internal/documents` — Owner-scoped document CRUD, tree listing, transactional move/reorder with recursive-CTE cycle detection, soft-delete into Trash, restore (with safe root fallback reparenting), permanent delete, empty Trash, 30-day purge, and FTS5 search.
  - `internal/server` — Echo router, cookie session middleware, domain-split HTTP handlers (`auth.go`, `workspaces.go`, `documents.go`), embedded SPA delivery, and Vite dev proxy (`frontend.go`).

---

## 3. Frontend (`web/`)

- **Core:** React 19, TypeScript, Vite 8 (`web/src/`).
- **Styling & UI:** Tailwind CSS v4 (`@tailwindcss/vite`), self-hosted variable fonts (`@fontsource-variable/inter` with optical sizing and true italics + `@fontsource-variable/jetbrains-mono`), shadcn/ui theme tokens and primitives (`components/ui/button.tsx`, `input.tsx`, `dialog.tsx` rendered via `createPortal(..., document.body)` so modals always overlay the full viewport), and `lucide-react` UI icons.
- **Block Editor:** `@blocknote/core`, `@blocknote/react`, `@blocknote/shadcn`, and `@blocknote/code-block` (Shiki), configured with a custom `folioSchema` in `web/src/lib/blocks.ts` that omits media blocks (`image`, `video`, `audio`, `file`).
- **Offline Icon System (`web/src/components/DocumentIcon.tsx`):** `@iconify/react/offline` (`addCollection`, zero external CDN requests) with dynamic `import()` code-splitting for:
  - `@iconify-json/fluent-emoji-flat`
  - `@iconify-json/lucide`
  - `@iconify-json/streamline-ultimate-color`
  - `@iconify-json/logos`
- **Routing:** `react-router` (`BrowserRouter`) for `/login`, `/signup`, `/w/:workspaceId`, `/w/:workspaceId/d/:docId`.
- **Drag & Drop:** `@dnd-kit/core` (`PointerSensor` with 5px distance threshold) with `before`, `inside`, and `after` droppable targets and client-side descendant cycle blocking.
- **API Client:** Typed `fetch` wrapper in `web/src/api/client.ts` calling relative `/api/...` URLs with `credentials: 'same-origin'`.
