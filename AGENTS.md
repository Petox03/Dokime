# Laravel for Go Application

This is a full-stack Laravel for Go application with an Inertia + Vue + TypeScript + Tailwind frontend.

## Project Layout

- `bootstrap/app.go` — Application options (`bootstrap.Options()`), routes, middleware, database drivers, migrations, seeders, commands, schedule, listeners, jobs, and services.
- `routes/` — Route definitions (`web.go`, `api.go`, `channels.go`).
- `handlers/` — Request handler packages organized by resource.
- `models/` — Database models (and `CurrentUser`).
- `services/` — Application services built in `services.New` and accessed via `services.From(ctx)`.
- `commands/` — Console commands and scheduled tasks.
- `jobs/` — Queued jobs.
- `events/` & `listeners/` — Application events and listeners.
- `database/` — Migrations, seeders, and factories.
- `resources/js/pages/` — Inertia Vue page components.
- `tests/feature/` — Feature and direct component tests using `tests.New(t)`.

## Commands

- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build` (or `npm run build:ssr` for SSR)

## Local development environment

Everything runs inside Docker — the host Windows machine has no Go, Node, or PHP project tooling. Always run commands inside the container, never on the host.

- `make up` starts the environment. The container's command is `laravel dev` (with `restart: unless-stopped`), so the web server, queue worker, and Vite start automatically — no manual `serve` step. The app is served at `http://localhost:8080` (host port 8080 → container port 8000, where `laravel serve` listens; port 8000 on the host is deliberately avoided because it collides with the user's work projects).
- `laravel dev` hot-reloads: saving a `.go` file rebuilds and restarts the server, frontend edits hot-reload through Vite. Do not restart things manually after code edits — check `make logs` instead.
- The Makefile is the interface for everything. Run `make` (no args) to list all targets. Every `laravel` command has a target with the same name (`make migrate`, `make route:list`, `make queue:failed`); pass arguments with `args`, e.g. `make make:migration args="create_posts_table"`. Lifecycle: `make up`/`down`/`stop`/`restart`/`logs`/`bash`/`ps`. Verification: `make test`/`vet`/`fmt`/`types`/`check`/`check-fix` or all at once with `make verify`.
- `make bash` opens a shell inside the container for anything the Makefile doesn't cover. Direct equivalent of any target: `docker compose exec app laravel <command>`.
- `make` targets execute inside the container via `docker compose exec`, so the container must be running (`make up` first) for any laravel/test/npm target to work.
- Windows caveat: the user's PowerShell profile may shadow `make` with a custom alias; if `make` behaves like `php artisan make:`, that's the host alias, not the Makefile.

## Commit conventions

Commits follow Conventional Commits (Angular type set), enforced by commitlint via a husky `commit-msg` hook. Show the commit message to the user for approval before committing. Never add `Co-Authored-By` or tool attribution.

Format: `<type>(<optional scope>): <imperative description in English>` — one commit, one type; if a change doesn't fit a single type, split it into separate commits.

Types: `feat` (new functionality), `fix` (bug fix), `perf` (performance), `build` (build system or dependencies), `ci` (pipelines), `chore` (maintenance), `docs`, `style` (formatting only), `refactor`, `revert`, `test`.

Breaking changes: append `!` after the type/scope, e.g. `feat(api)!: drop support for legacy tokens`.

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + Vue + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.
