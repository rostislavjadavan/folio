# AGENTS.md — kibinotes

This guide defines working rules, architectural boundaries, and verification steps for coding agents working on **kibinotes**.

## Source of Truth & Spec Maintenance

- Read the specification under [`docs/`](./docs/README.md) before making product, schema, API, or frontend architecture decisions:
  - [`docs/product.md`](./docs/product.md) — product behavior & UX rules
  - [`docs/architecture.md`](./docs/architecture.md) — deployment contract, backend packages & frontend stack
  - [`docs/data-model.md`](./docs/data-model.md) — SQLite schema, FTS5 & migrations
  - [`docs/api.md`](./docs/api.md) — `/api/*` HTTP endpoints & contracts
  - [`docs/roadmap.md`](./docs/roadmap.md) — planned iterations & changelog
- **Mandatory after every iteration:** Whenever an iteration introduces or changes features, data models, API endpoints, dependencies, or UX behavior, update the relevant files under [`docs/`](./docs/README.md) (including [`docs/roadmap.md`](./docs/roadmap.md)'s Changelog) before handing off the work so the spec never drifts from the implementation.

---

## Core Architecture & Deployment Contract

Keep the Mosaic Stack Starter deployment contract intact:

- **One Go binary** (`kibinotes`), **one SQLite database** (`./kibinotes.db`, overridable via `DATABASE_PATH`), and **one embedded React SPA** (`web/dist`).
- Do not make Go depend on Node at runtime or serve source files directly. Production assets come strictly from `web/embed.go` (`//go:embed all:dist`).
- Keep `web/dist/.gitkeep` tracked so `go:embed` succeeds before a frontend build.
- Keep Vite's production `base` (`/static/app/`) aligned with Go's static route, and keep `make dev` working behind `http://localhost:8080` (Go serves `/api/*` and reverse-proxies everything else to Vite for HMR without CORS).

---

## Backend Conventions (`cmd/`, `internal/`)

- `cmd/kibinotes/main.go` is composition only: load config, open DB, run migrations, start background jobs (Trash purge), wire repositories/services/server, and start Echo.
- Organize domain logic in focused packages under `internal/` (`config`, `db`, `auth`, `workspaces`, `documents`, `server`).
- Repositories accept `context.Context`; HTTP handlers pass `c.Request().Context()`.
- All JSON API routes live under `/api` in `internal/server`, split by domain (`auth.go`, `workspaces.go`, `documents.go`).
- Validate all inputs explicitly and return structured 4xx errors for client mistakes; let unexpected errors flow to Echo's centralized error handler/logger.

### SQLite & Migrations (`internal/db`)
- Use pure-Go `modernc.org/sqlite` (no CGO).
- Keep `PRAGMA foreign_keys = ON`, `PRAGMA busy_timeout = 5000`, WAL mode for file DBs, and single open connection unless concurrency demands change.
- Append new migrations with the next integer ID; **never edit a migration already shipped**.
- Use `?` placeholders and explicit SQL transactions for all multi-statement writes (signup provisioning, workspace creation with root doc, document move/reorder, Trash operations, account deletion).
- Remember SQLite `ON DELETE CASCADE` does not fire triggers — explicitly maintain `documents_fts` on cascade/soft-delete/restore/purge operations.
- Unit-test repositories against `:memory:` SQLite databases.

### Domain & Security Invariants
- **Ownership:** Every workspace, document, move, search, and Trash endpoint must scope queries by the authenticated user's `owner_id`. Never trust client-supplied user IDs.
- **Sessions & Passwords:** Hash passwords with `bcrypt`. Store only SHA-256 hashed session tokens in SQLite, sent via `HttpOnly`, `SameSite=Lax` cookies.
- **Single Root Document:** Every workspace must always have exactly one active root document (`is_root = 1`, `parent_id IS NULL`, `deleted_at IS NULL`). Reject attempts to trash, delete, or move a root document, and reject creating a non-root document with `parent_id = NULL`.
- **Tree & Trash Integrity:** On document move, verify both source and target are active in the same workspace and prevent cycles into self/descendants. On restore, reparent to the workspace root if the original parent is still trashed. Re-index active sibling positions inside a transaction.
- **Workspace Delete Guard:** Prevent deleting a user's last remaining workspace.

---

## Frontend Conventions (`web/`)

- Stack: React 19, TypeScript, Vite 8, Tailwind CSS v4, shadcn/ui primitives, BlockNote (`@blocknote/core`, `@blocknote/react`, `@blocknote/shadcn`, `@blocknote/code-block`), `@iconify/react/offline`, `react-router`, and `@dnd-kit/core`.
- Keep all frontend code under `web/src/` (`api/`, `components/`, `pages/`, `hooks/`, `lib/`).
- Always call relative `/api/...` URLs so dev and production share the same origin and cookies.
- Render modal overlays via `createPortal(..., document.body)` (`components/ui/dialog.tsx`) so sidebar CSS transforms cannot trap fixed dialogs.
- **BlockNote v1 schema:** Strip media blocks (`image`, `video`, `audio`, `file`) from the BlockNote schema and slash menu until Iteration 2 media support is implemented.
- **Autosave:** Debounce editor & title updates, show clear save state, and flush pending changes on document switch and unload.

---

## Verification Checklist

Before finishing any change or iteration:

1. Run backend tests and frontend typecheck/build:
   ```sh
   make check
   make build
   ```
2. For backend/API changes, verify unit tests cover authorization boundaries, root-document invariants, tree move/cycle edge cases, and Trash retention/restore rules.
3. For routing/frontend/serving changes, run the built `./kibinotes` binary and verify `/api/health`, `/`, `/static/app/*`, client-side routes (`/w/.../d/...`), and dev-proxy HMR via `http://localhost:8080`.
4. Confirm [`docs/`](./docs/README.md) reflects any changes made in this iteration (including [`docs/roadmap.md`](./docs/roadmap.md)).
