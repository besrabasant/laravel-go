# Laravel for Go Application

This is a full-stack Laravel for Go application with an Inertia + React + TypeScript + Tailwind frontend.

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
- `resources/js/pages/` — Inertia React page components.
- `tests/feature/` — Feature and direct component tests using `tests.New(t)`.

## Commands

- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build` (or `npm run build:ssr` for SSR)

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Model finite states and categories with named enum types instead of passing bare strings or integers. Use `iota` for numeric enums and bit flags; when values are persisted or sent over JSON/MCP, use typed string constants with explicit stable wire values and validate unknown values at the boundary. Keep enum definitions with their owning domain and avoid ordinal values as a wire or database contract.
- Prefer maintained, standards-conformant libraries for protocol, cryptographic, storage, and infrastructure features. The user has authorized this project to replace libraries, compose multiple libraries, or maintain an upstream-derived component when that is demonstrably the better-supported and lower-complexity option; do not ask again for that authorization. Before choosing, compare the supported standard/draft revision, interoperability evidence, security advisories and audit status, license, platform support, persistence and secret-handling needs, maintenance health, and end-to-end integration cost. Record the decision and the integration cost in the relevant design/security documentation. Do not infer interoperability from matching names or provisional code points; run independent wire-level vectors.
- Keep library boundaries small and explicit. Estimate adapter, persistence, migration, operational, and long-term upgrade work for both a direct integration and a multi-library design. Use multiple libraries when each has a distinct, well-supported responsibility and their wire/data contracts can be tested; do not add a second implementation only to wrap or duplicate the first.
- If integration complexity is materially greater than maintaining a small upstream-derived fork, a local fork or copied component may be considered when the license permits it. Preserve the upstream license and notices, record the exact source revision and every local patch, retain upstream conformance tests, and document who owns security updates. Do not copy or modify cryptographic primitives or protocol state machines as a complexity shortcut; a fork of those components requires a written threat model, independent protocol/cryptography review, interoperability and negative-vector coverage, fuzzing where applicable, and an explicit record that the user's project-level authorization does not replace those engineering gates.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
