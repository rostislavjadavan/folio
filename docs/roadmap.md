# Roadmap & Changelog

## Planned Future Iterations

### Iteration 2 — Media (Images & Files)
- Local file storage directory (`DATA_DIR/uploads` or SQLite blob store) with `POST /api/workspaces/:workspaceId/uploads` and auth-checked `GET /api/uploads/:id`.
- Wire BlockNote's `uploadFile` handler and re-enable image/file blocks in `kibinotesSchema`.
- MIME type & size validation, raised Echo body limit for upload routes, and orphan cleanup on permanent document/workspace deletion.

### Upcoming & Backlog
- **Document version history:** Point-in-time snapshots and diff/restore.
- **Databases / structured views:** Table/board/list collections inside workspaces.
- **Collaboration:** Multi-user workspace sharing, invitations, and real-time sync.
- **Account recovery & SSO:** Optional email verification, password reset, and OAuth.
- **Portability:** Markdown / JSON export and import built into the UI.

---

## Changelog

- **2026-12-05 — Initial spec:** Drafted kibinotes v1 product and technical specification.
- **2026-12-05 — Iteration 1 (Core v1):** Bootstrapped from `mosaic-stack-starter`; implemented SQLite schema + FTS5 search, username/password cookie auth (`kibinotes_session`, bcrypt), multi-workspace CRUD with single-root invariant and delete guard, hierarchical document tree with transactional move/reorder & cycle detection, React 19 + Tailwind CSS v4 + shadcn/ui + BlockNote (`@blocknote/shadcn`, `@blocknote/code-block`, media blocks stripped), `@dnd-kit/core` drag-and-drop sidebar tree, and `Cmd/Ctrl+K` quick search.
- **2026-12-05 — Tree & Editor Polish:** Eliminated sidebar tree refetch/blink on page switches; compacted Notion-style sidebar tree (hover swaps page icon for expand/collapse chevron, directly draggable page names, hover-only action buttons, tighter indentation, branches collapsed by default with per-browser `localStorage` persistence, auto-expand & scroll on direct URL navigation); scaled code block and inline code typography to match body text.
- **2026-12-05 — Document Icons:** Added migration `2` (`documents.icon`) and a 3-tab searchable offline Iconify picker (**Fluent**, **Simple** with 8 color swatches, **Tech** combining Streamline Ultimate Color hardware/networking icons + SVG logos) synced across editor, sidebar tree, breadcrumbs, and quick search.
- **2026-12-05 — Workspace Settings & Icons:** Added migration `3` (`workspaces.icon`, `workspaces.color`), extended `PATCH /api/workspaces/:workspaceId`, portaled `<Dialog>` to `document.body`, and introduced a unified **Workspace settings** dialog with icon/letter selection, 11 background color swatches (plus transparent `none` for icons), renaming, and inline delete confirmation.
- **2026-12-05 — User Settings:** Added `DELETE /api/auth/me`, upgraded theme persistence to `Light / Dark / System` with live OS tracking, and added the **User settings** dialog from the sidebar footer (Appearance, Log out, username-confirmed Delete everything).
- **2026-12-05 — Trash:** Added migration `4` (`documents.deleted_at`), soft-delete into Trash with FTS cleanup, Trash API endpoints (`list`, `restore`, `permanentDelete`, `empty`), 30-day automatic purge worker, and a searchable **Trash** modal with restore, permanent delete, and Empty trash controls.
- **2026-12-05 — Docs restructure:** Moved monolithic `spec.md` into focused documents under `./docs/`.
- **2026-12-05 — Internal Page Links & Link UX:** Fixed pointer cursor on editor links and intercepted same-origin `/w/...` clicks for same-tab SPA navigation; added custom `pageLink` inline content spec and `/link` (`/page`) slash command modal with workspace page search, live target icon/title rendering, optional custom text, icon toggle, and inline pill editing.
- **2026-12-05 — REST API & Streamable HTTP MCP:** Added migration `5` (`api_keys`, `api_key_workspaces`), `internal/blocks` (canonical `Block[]` JSON Schema, UUID normalization, server-side FTS text extraction, surgical `append`/`insert`/`update`/`delete` block mutations), `internal/apikeys` (SHA-256 hashed `kbn_...` Bearer keys scoped by API/MCP, read/write, and specific or all-including-future workspaces), dual session/Bearer auth on `/api/*` plus `/api/schema/blocks` and `/blocks` mutation endpoint, Streamable HTTP MCP server at `/mcp`, and the **API & MCP** tab in User Settings.
- **2026-12-07 — Editorial Design & Content Polish:** Bundled self-hosted `Inter Variable` (with optical sizing and true italics) and `JetBrains Mono Variable`; tuned warm light and graphite dark palettes and mapped all BlockNote theme/highlight variables; redesigned code blocks to use subtle theme-aware surfaces with light/dark Shiki syntax tokens; calibrated heading hierarchy, editorial line-height, custom checkboxes, flush-aligned tables, link styling, auto-wrapping page title, compact inline page links without trailing hover gaps, generous horizontal canvas gutters (`max-w-[900px]`), and borderless top bar / refined sidebar chrome.
- **2026-12-07 — Rename to kibinotes:** Renamed application, Go module (`kibinotes`), binary (`./kibinotes`), default DB (`./kibinotes.db`), session cookie (`kibinotes_session`), API key prefix (`kbn_`), MCP server/schema URI (`kibinotes://schema/blocks`), frontend symbols & `localStorage` keys (`kibinotes:*`), and documentation from Folio to `kibinotes`.
- **2026-12-08 — Disable Sign-up Mode:** Added `ALLOW_SIGNUP` config (default `true`), public `GET /api/auth/config`, `403` guard on `POST /api/auth/signup` when disabled, and updated `/login` + `/signup` UI to hide/disable registration while keeping existing account login active.
- **2026-12-08 — Release Workflow:** Added `.github/workflows/release.yml` to build a static `kibinotes-linux-amd64` binary and SHA-256 checksum on `v*.*.*` tags and publish them to a GitHub Release.
- **2026-12-08 — Password Update:** Added session-only `PATCH /api/auth/password` with current-password verification, bcrypt hash update, transactional revocation of other sessions + current session rotation, and an inline **Change password** form under **User settings → General**.
- **2026-12-09 — Classic Emoji Icon Tab:** Added a classic native Unicode **Emoji** tab in the first position of the icon picker (`emoji:<hex-codepoints>`) with category filters, offline keyword search (`unicode-emoji-json` + `emojilib`), and synchronous container-scaled emoji rendering across documents, sidebar tree, breadcrumbs, quick search, page links, and workspace avatars.
- **2026-12-09 — Multi-Column Layouts:** Added `@blocknote/xl-multi-column` to `kibinotesSchema` and `DocumentEditor`, enabling Two Columns / Three Columns slash commands (`/col`, `/2col`, `/3col`), Notion-style side-by-side drag-and-drop, resizable column dividers, responsive mobile stacking, and `columnList`/`column` schema docs + tests in `internal/blocks`.
- **2026-12-09 — Notion-Style Sidebar Drag Reordering:** Replaced tiny competing `before`/`after` droppable strips with pointer-first collision detection and vertical row drop zones (top/bottom ~28% shows a depth-indented blue insertion line with dot to reorder between any two documents; middle ~44% nests inside with 600ms hover auto-expand for collapsed folders).
- **2026-12-09 — Icon-less Callout Block:** Added a custom `callout` layout container block (`/callout`) without an icon and with an on-hover top-right background color picker (10 light/dark-aware tones), supporting arbitrary nested child blocks, FTS5 extraction, and REST/MCP block mutations.
