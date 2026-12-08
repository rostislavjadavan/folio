# kibinotes

A self-contained, early-Notion-style notes application built with Go, Echo, pure-Go SQLite, React 19, Tailwind CSS, shadcn/ui, and BlockNote. Production builds compile into a single Go binary with the frontend embedded.

See [`docs/`](./docs/README.md) for the product and technical specification.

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
