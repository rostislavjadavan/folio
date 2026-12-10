# Product Behavior & UX

## 1. Authentication & Accounts

- **Credentials:** Username + password (`POST /api/auth/signup`, `POST /api/auth/login`, `POST /api/auth/logout`, `GET /api/auth/me`, `PATCH /api/auth/password`, `DELETE /api/auth/me`).
- **Sign-up:** Open by default (`ALLOW_SIGNUP=true`); set `ALLOW_SIGNUP=false` to disable public registration (`POST /api/auth/signup` returns `403`, `/login` hides the registration link, and `/signup` shows a disabled notice). No email field, email verification, password reset, or SMTP dependency.
- **Username rules:** Trimmed, case-insensitive uniqueness (`COLLATE NOCASE`), 3–32 characters (`[a-zA-Z0-9_-]`).
- **Password rules:** 8–72 characters, hashed with `bcrypt` (`golang.org/x/crypto/bcrypt`).
- **Sessions:** 32-byte random token, SHA-256 hashed in SQLite `sessions` (30-day TTL), delivered via `kibinotes_session` `HttpOnly`, `SameSite=Lax` cookie (`Secure` when `COOKIE_SECURE=true`).
- **Onboarding:** Successful sign-up atomically provisions the user, a default workspace (`Personal`), and its single root document (`Home` with a short welcome guide), then signs the user in.
- **Account deletion:** Users can permanently delete their account, all owned workspaces, documents, FTS entries, and sessions from **User settings** after typing their username to confirm.

---

## 2. Workspaces

- Users can own multiple personal workspaces (no sharing or invitations in v1).
- **Switcher & Settings:** Users switch or create workspaces from the sidebar header dropdown. A unified **Workspace settings** dialog manages:
  - **Icon & badge color:** Pick any icon from the 4-tab offline icon picker or switch back to a letter badge (**Use letter**), paired with 11 background color swatches (plus a transparent `none` option when using an icon). Default-colored Simple (Lucide) icons inherit contrasting badge foreground color.
  - **Rename:** Update the workspace name (1–80 characters).
  - **Delete:** Inline 2-step confirmation. Deleting a user's last remaining workspace is blocked (`400`). Deleting a workspace cascades to all its documents and FTS entries.
- **Single-root invariant:** Creating a workspace always creates its single root document (`is_root = 1`, `parent_id = NULL`) in the same transaction.
- **Isolation:** Every workspace, document, search, and Trash endpoint enforces `workspace.owner_id == currentUser.id`.

---

## 3. Document Tree & Left Sidebar

- **Single root per workspace:** Every workspace has exactly one root document (`parent_id IS NULL`, `is_root = 1`). All other documents are descendants under that root.
- **Root document rules:** Editable and renamable like any page, but cannot be moved or trashed/deleted.
- **Creating pages:** Add a child page under any active document (including root) from the sidebar tree hover `+` action or the sidebar **New page** button.
- **Compact Notion-style tree:**
  - Branches start **collapsed by default**, with the workspace root expanded so top-level sections are visible immediately.
  - For pages with children, hovering a row swaps its page icon for an expand/collapse chevron; leaf pages display only their icon without reserving an empty chevron column.
  - Hover action buttons (`+`, Trash) occupy space only on row hover/focus.
  - Expand/collapse state persists per browser in `localStorage` (`kibinotes:expanded:<workspaceId>`).
  - Navigating directly to any nested document (URL, reload, `Cmd/Ctrl+K`, or internal page link) automatically expands its ancestor chain and scrolls it into view without fighting subsequent manual collapses.
- **Drag & Drop:** Dragging directly on any non-root page name (5px activation threshold) uses pointer-position drop zones on each row — top/bottom ~28% shows a depth-indented blue landing line with endpoint dot to reorder before/after siblings (including between an expanded parent and its first child), and the middle ~44% highlights the row to nest inside it (auto-expanding collapsed folders after 600ms hover). Server validates same workspace, non-root source, and cycle prevention, then re-indexes sibling positions transactionally.
- **Trash (Soft Delete & 30-Day Retention):**
  - Deleting a non-root page moves it and its active subtree into Trash (`deleted_at` timestamp set), removes them from the active tree and FTS5 search, and re-indexes remaining siblings.
  - Deleting a page with children prompts for confirmation before moving the subtree to Trash. If the currently open document (or an ancestor) is trashed, kibinotes navigates to its parent or the workspace root.
  - The sidebar **Trash** button (with live item count badge) opens a searchable Trash modal listing trashed pages, subpage counts, and days remaining before automatic deletion.
  - **Restore:** Moves a trashed page and its trashed descendants back into the active tree and FTS5 index. If its original parent is still trashed or missing, it is reparented under the workspace root.
  - **Permanent delete & Empty trash:** Users can permanently delete individual trashed items or empty the entire workspace Trash.
  - **Auto-purge:** Trashed pages older than **30 days** are permanently deleted automatically (on server startup, every 6 hours, and whenever Trash is listed).

---

## 4. Document Editor, Icons & Persistence

- **Title & Icon:** Auto-wrapping page title above the BlockNote editor (aligned flush with the document icon and content column, with hover-revealed **Add icon** when unset), paired with a 4-tab searchable offline icon picker:
  1. **Emoji** — Classic native Unicode emojis (`emoji:<hex-codepoints>`) organized by standard Unicode categories with keyword search (`unicode-emoji-json` + `emojilib`) and synchronous native emoji rendering.
  2. **Fluent** — Microsoft Fluent flat color emoji (`fluent:*`, skin-tone duplicates filtered out).
  3. **Simple** — Lucide vector icons (`lucide:*[:color]`) with 8 color swatches (Default, Gray, Red, Orange, Yellow, Green, Blue, Purple).
  4. **Tech** — Colored computer hardware/networking/infrastructure icons from Streamline Ultimate Color (`streamline:*`, with search aliases for `motherboard`, `cpu`, `ram`, `ssd`, `hdd`, `ethernet`, `rj45`, `lan`, `firewall`, `ups`, `nas`) followed by SVG brand/software logos (`logos:*`).
  - Title and icon updates sync live to the sidebar tree, breadcrumbs, quick search, and browser `<title>`.
- **Block Editor:** [BlockNote](https://github.com/TypeCellOS/BlockNote) via `@blocknote/shadcn` + `@blocknote/code-block` (Shiki syntax highlighting), styled with an editorial Notion/Capacities-inspired reading canvas (`max-w-[900px]` centered container with balanced horizontal gutters, self-hosted `Inter Variable` optical-sizing sans with true italics and `JetBrains Mono Variable` monospace, warm paper light & graphite dark palettes, and calibrated heading scale).
  - **Enabled blocks (v1):** Paragraphs, headings (H1–H6 scaled cleanly beneath the page title), bullet/numbered/check lists (custom checkboxes and subtle nesting guides), blockquotes, subtle theme-aware code blocks (soft light surface with `github-light` Shiki tokens in light mode, warm graphite surface with `github-dark` tokens in dark mode, scaled to `0.825rem`), tables (aligned header tint and subtle borders), icon-less **Callout** container blocks (`/callout` with hover-revealed background color picker across 10 light/dark-aware tones), multi-column layouts (2- and 3-column layouts via `/columns` / `/2col` / `/3col` slash commands or dragging blocks side-by-side, with resizable column dividers and vertical stacking on narrow screens), dividers, and inline formatting (bold, italic, underline, strikethrough, bordered inline code pills, themed links with pointer cursor; internal `/w/...` links navigate in-place via the SPA router while external links open in a new tab).
  - **Internal Page Links (`/link` / `/page`):** Typing `/link` or `/page` opens the **Link to page** slash command modal to search pages in the active workspace, optionally specify custom link text (or leave blank to stay synced with the target page's live title), and toggle whether to display the target page's live icon. Inserted as a custom `pageLink` inline pill with an on-hover edit button and same-tab SPA navigation.
  - **Child Pages Block (`/subpages` / `/children`):** Typing `/subpages` or `/children` inserts a live, content-width (`fit-content`) `childPages` block displaying direct child pages in sidebar order with live icons, titles, and same-tab SPA navigation (deleting the block never deletes pages). Its hover-revealed toolbar provides a quick `+` new-subpage action, a **Configure** popover (choose **This page** or any active workspace page as the source parent, and toggle individual subpages on/off via an opt-out exclusion list so newly created subpages appear automatically), and a **Background color** picker (`transparent` default with no box/border plus the 10 light/dark Callout tones). Empty, all-hidden, and missing-source states include inline actions.
  - **Disabled blocks (v1):** Media blocks (`image`, `video`, `audio`, `file`) are stripped from the schema and slash menu until Iteration 2.
- **Autosave:** Debounced `PATCH` (~600ms) for title and block edits; immediate save for icon changes; inline status indicator (`Saving…`, `Saved`, `Error — Retry`); flushes pending edits on document switch and `beforeunload` (`keepalive`). Last-write-wins concurrency in v1.
- **Storage format:** Native BlockNote `Block[]` JSON stored in `content_json`, alongside extracted plain text in `content_text` for FTS5 indexing.

---

## 5. Quick Search (`Cmd/Ctrl+K`)

- Opened via `Cmd+K` / `Ctrl+K` or the sidebar **Search** button.
- Searches active documents in the current workspace by title (5x BM25 weight) and `content_text` using SQLite FTS5.
- Displays document icon, title, breadcrumb path, and text snippet; when the query is empty, acts as a recent-pages quick switcher.

---

## 6. User Settings & Layout

- **User settings dialog:** Opened by clicking `@username` in the sidebar footer, organized into three tabs:
  - **General:**
    - **Appearance:** Segmented **Light / Dark / System** theme preference stored per browser in `localStorage` (`kibinotes:theme`), tracking OS `prefers-color-scheme` changes live and synced to BlockNote.
    - **Password:** Update account password (requires current password + confirmed new password of 8–72 characters); revokes all other browser sessions and rotates the current session cookie.
    - **Session:** Log out (flushes pending editor saves first).
  - **API & MCP:**
    - **Endpoints & MCP client config:** Copyable Streamable HTTP MCP URL (`/mcp`), REST API base URL (`/api`), Block JSON Schema URL (`/api/schema/blocks`), and a ready-to-paste MCP client JSON snippet.
    - **Scoped access keys:** Create and revoke `kbn_...` Bearer keys scoped by service (**Both**, **API**, or **MCP**), permission (**Read-only** or **Read & write**), and workspaces (**All workspaces including future** or **Selected workspaces**). Secrets are revealed once at creation time and stored only as SHA-256 hashes.
  - **Danger zone:** Delete everything (requires typing username to confirm).
- **Routes:**
  - `/` — Redirects authenticated users to their last visited workspace/document (`kibinotes:lastLocation`) or first workspace root, and unauthenticated users to `/login`.
  - `/login`, `/signup` — Auth screens.
  - `/w/:workspaceId` and `/w/:workspaceId/d/:docId` — Main app shell (collapsible sidebar, top bar with clickable breadcrumbs & save state, centered document canvas).
