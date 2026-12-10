# kibinotes

A self-contained, early-Notion-style notes application built with Go, Echo, pure-Go SQLite, React 19, Tailwind CSS, shadcn/ui, and BlockNote. Production builds compile into a single Go binary with the frontend embedded — no CGO, no runtime Node dependency, and no external CDNs.

![kibinotes workspace in light mode](./docs/screenshots/workspace-light.png)

## Highlights

- **Single binary, single SQLite file:** Pure-Go `modernc.org/sqlite` with embedded React SPA assets and zero external runtime services.
- **Workspaces & nested document tree:** Multiple workspaces with custom icon/color badges, collapsible sidebar hierarchy, Notion-style drag-and-drop reordering & nesting, and a 30-day Trash with restore.
- **Rich editorial block editor:** Headings, lists, checklists, tables, syntax-highlighted code blocks (Shiki), 2- and 3-column layouts, icon-less callout containers with selectable background tones, and live internal `/link` page pills.
- **Offline 4-tab icon picker:** Classic native Unicode emojis with category filters & keyword search, Microsoft Fluent color icons, colorable Lucide icons, and Tech/homelab hardware & brand logos.
- **Instant full-text search (`Cmd/Ctrl + K`):** BM25-ranked SQLite FTS5 search with breadcrumb paths and snippets.
- **REST API & Streamable HTTP MCP server:** Create scoped `kbn_...` Bearer keys (API / MCP / both, read-only or read/write, specific or all workspaces) so AI agents and scripts can read, search, and surgically edit blocks.
- **Warm Light & Graphite Dark themes:** Follow OS preference or switch manually per browser.

## Screenshots

### Dark Mode, Multi-Column Callouts & Code Blocks
![kibinotes dark mode editor showing 3-column callouts and syntax-highlighted YAML](./docs/screenshots/workspace-dark.png)

### Instant FTS5 Quick Search (`Cmd/Ctrl + K`)
![Quick search modal with live full-text results and snippets](./docs/screenshots/quick-search.png)

### Offline 4-Tab Icon Picker
![Offline icon picker showing classic Emoji, Fluent, Simple, and Tech tabs](./docs/screenshots/icon-picker.png)

### REST API & MCP Access Keys
![User settings API and MCP tab with endpoints and scoped Bearer keys](./docs/screenshots/api-mcp-settings.png)

See [`docs/`](./docs/README.md) for the full product and technical specification.

## Quick Start

Requirements: [mise](https://mise.jdx.dev/) (recommended) and GNU Make. No C compiler is needed (`modernc.org/sqlite` is pure Go).

Run in development (Go + Air + Vite HMR behind one URL):

```sh
mise trust
make dev
```

Open `http://localhost:8080`.

Build and run the self-contained production binary:

```sh
make build
./kibinotes
```

## Configuration

| Environment Variable | Default | Description |
|---|---|---|
| `APP_ADDRESS` | `:8080` | HTTP listen address |
| `DATABASE_PATH` | `./kibinotes.db` | Path to the SQLite database file |
| `COOKIE_SECURE` | `false` | Set `true` when serving over HTTPS |
| `ALLOW_SIGNUP` | `true` | Set `false` to disable new user sign-ups (existing accounts can still sign in) |

## Commands

| Command | Purpose |
|---|---|
| `make dev` | Run Go/Air and Vite behind `http://localhost:8080` |
| `make build` | Build frontend and compile the embedded `./kibinotes` binary |
| `make test` | Run Go unit and API tests |
| `make check` | Run Go tests and frontend typecheck/build |
| `make clean` | Remove build artifacts |
