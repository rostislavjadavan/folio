# kibinotes Specification

Living product and technical specification for **kibinotes**, an early-Notion-style self-contained personal notes application.

## Documents

| Document | Covers |
|---|---|
| [Product Behavior](./product.md) | Accounts, workspaces, drag-and-drop tree, Trash, BlockNote editor, icons, search, user settings, and layout |
| [Architecture & Stack](./architecture.md) | Single-binary deployment, Go backend packages, background workers, and React/Tailwind/BlockNote frontend |
| [Data Model](./data-model.md) | SQLite schema, constraints, FTS5 full-text search, and numbered migration history |
| [HTTP API](./api.md) | Cookie authentication contract and `/api/*` endpoints for auth, workspaces, documents, search, and Trash |
| [Roadmap & Changelog](./roadmap.md) | Planned iterations (media, API/MCP settings, collaboration) and shipped iteration history |

## Product Summary

- Users sign up and sign in with a username and password (no email/SMTP required).
- Each user owns one or more personal **workspaces**, customizable with an icon or colored letter badge.
- Every workspace contains a hierarchical tree of **documents** anchored by a **single default root document**.
- Documents are edited with **BlockNote** (rich text, lists, checklists, quotes, tables, syntax-highlighted code blocks) with debounced autosave, customizable offline icons, `Cmd/Ctrl+K` FTS5 search, and a 30-day **Trash**.
- Production builds compile into a single Go binary (`./kibinotes`) with the React SPA embedded and one SQLite database file (`./kibinotes.db`).
