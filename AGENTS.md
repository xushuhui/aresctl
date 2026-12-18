# Repository Guidelines

## Project Overview

`aresctl` is the zero-dependency CLI companion of the [Ares](https://github.com/xushuhui/ares) Go web framework (module `github.com/xushuhui/aresctl`, Go 1.27.0+, Go standard library only). Three subcommands: scaffold a project (`new`), generate handler/CRUD boilerplate (`generate`), and generate an OpenAPI 3.0 JSON spec from source comments (`openapi`). Not a library; no exported API consumed elsewhere.

## Architecture & Data Flow

Single package `cmd/`, thin `main.go`. `runArgs` in `cmd/root.go` dispatches subcommands with stdlib `flag.NewFlagSet`; each subcommand struct has a `Run() error` method. All paths are relative to the **current working directory**.

| Command | Flow |
| --- | --- |
| `new <project-name>` | `git clone` ares-layout -> delete `.git` -> rewrite `go.mod` module path (preserving template deps, stripping local `replace => /...`) -> `git init` (failure only warns) |
| `generate <handler\|crud> <name>` | `capitalize(name)` -> inline `text/template` -> write `internal/handler/<name>.go`; `crud` additionally writes `api/<name>.go` (Request/Response structs) |
| `openapi` | `go/parser` walks `internal/server/*.go` for route calls + `api/*.go` for structs -> `buildPaths`/`buildOperation` -> `encoding/json` -> `./openapi.json` |

### `openapi` conventions
- Route detection (`parseRoutes`): top-level statements inside any `FuncDecl` of the form `x.GET|POST|PUT|DELETE("<literal path>", recv.Handler)`. The path must be a string literal; the handler must be a selector expression (`h.Create`), whose `Sel.Name` is the handler name.
- Annotation: comment on the **line immediately above** the route call; `// Summary @tag TagName` splits into summary + tag.
- Schema linkage is by **naming convention**: handler `Foo` <-> `FooRequest` (POST/PUT body; GET query params) and `FooResponse` (200 body). Structs live in `api/`; `json`/`query` tags give property names, trailing/leading field comments give descriptions.
- Operations reference `#/components/schemas/ErrorResponse` for 400/500; it resolves when `api/` defines `ErrorResponse`.
- `generate crud` templates emit `Create/Update/List<Name>...` types matching this convention; keep the two in sync when editing either.

## Key Directories

- `cmd/` — all logic and tests (`root.go`, `new.go`, `generate.go`, `openapi.go`, `new_test.go`, `openapi_test.go`).
- repo root — `main.go` (calls `cmd.Execute()`, prints `Error: ...` to stderr, exit 1), `README.md`, `README.zh.md`.

## Development Commands

```bash
go build -o aresctl             # build (binary is untracked output)
go run . --help                 # run without building
go run . generate crud product  # exercise a command (writes into cwd — use a scratch dir)
go test ./...                   # all tests (offline)
go vet ./...
gofumpt -l cmd/
```

## Runtime/Tooling Preferences

- Go 1.27.0+ toolchain, standard library only (zero third-party dependencies in `go.mod`). Adding a module requires explicit approval.
- External requirements by command: `new` needs `git` binary + network to github.com; `generate` and `openapi` use local filesystem only.
- Commands mutate the current directory; never run them from the repo root during development.

## Testing & QA

- Stdlib `testing` only. `cmd/new_test.go` covers `rewriteGoMod` and CLI arg validation; `cmd/openapi_test.go` covers OpenAPI JSON generation and error paths using `t.TempDir()`.
- Before finishing a change: `go build ./... && go vet ./... && go test ./...`.
- Update both `README.md` and `README.zh.md` when changing CLI behavior.
