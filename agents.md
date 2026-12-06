# Agents

## Project Context
- **Language**: Go 1.27+ (`go.mod` specifies `go 1.27.4`)
- **Frameworks**: Labstack Echo v5
- **Primary database**: MariaDB 12.1+ (`mariadb:12.3` in `compose.yaml`)
- **Queue & Worker**: Redis 8+ (`redis:8.10-alpine`), Asynq background worker
- **Logging**: Grafana Loki (custom `slog` handler)
- **Mail**: Mailpit (local SMTP)

## Project Structure
- `bin/`: Service binaries
- `cmd/`: Service entrypoints:
  - `auth`: Authentication and user invitation/reset service
  - `binbogami`: Primary API gateway / combined service
  - `content`: Content service (stub)
  - `finance`: Finance management service
  - `user`: User management and configuration service
  - `worker`: Redis-backed Asynq background task worker (OCR handling)
- `database/`: SQL queries for database schema (`schema.sql`) and fixtures (`fixtures.sql`)
- `internal/`: Core code (API routing, database repositories, HTTP handlers, queue workers, domain services)
- `templates/`: HTML email templates (`invitation.html`, `reset_password.html`)
- `var/`: Runtime generated code such as logs (`var/logs`) and Docker volumes (`var/volumes`)

## Service Oriented Architecture
- Every service is a separate `main.go` in its `cmd/` subdirectory.
- HTTP API services run on dedicated ports configured via `.env` (`APP_PORT=8101`, `AUTH_SERVICE_PORT=8101`, `USER_SERVICE_PORT=8103`, `FINANCE_SERVICE_PORT=8104`).
- Asynchronous background tasks are processed by the `worker` service via Asynq and Redis.

## UI
- [Web application](https://github.com/jurgisjaska/binbogami-web) built with Vue 3 
- [Desktop application](https://github.com/jurgisjaska/binbogami-desktop) built with GTK 4.
- Mobile (Android) application built with Kotlin.

## Development Workflow
- **Linting & Formatting**: Always run `go fmt ./...` before suggesting code.
- **Dependencies**: Use `go mod tidy` after adding new imports.
- **Testing**:
  - Run full test suite: `go test -v -cover -coverprofile=coverage.out ./...` or `make test`
  - Run package-focused tests: `go test -v ./internal/<package>/...`
  - Prefer table-driven tests.
- **Make**: Use GNU Make for workflow automation:
  - `make build`: Build `binbogami` binary into `./bin/`. Override with `SERVICE=<service>` (e.g., `make build SERVICE=auth` or `make build SERVICE=auth,finance,worker`).
  - `make run`: Build and run services locally.
  - `make test`: Run tests with coverage reporting.
  - `make up` / `make down`: Start / stop Docker containers (`mariadb`, `redis`, `loki`, `grafana`, `mailpit`, `seaweedfs`).
  - `make setup`: Initialize local setup (creates `.env`, installs dependencies, sets up `/etc/hosts` and Docker network).
  - `make schema`: Apply database schema from `database/schema.sql`.
  - `make fixtures`: Load test fixtures from `database/fixtures.sql` (all fixture users share the password `foobar123`).

## Git, Branching & Commits
- **Branching**:
  - Branch off an up-to-date `main` for new work; do not commit directly to `main` unless explicitly requested.
  - Use `<type>/<short-kebab-description>` naming:
    - `feature/` — new functionality (e.g., `feature/s3-receipt-storage`)
    - `fix/` — bug fixes (e.g., `fix/worker-gemini-error-handling`)
    - `refactor/` — internal restructuring without behavior changes
    - `chore/` — tooling, dependencies, Docker, or documentation (e.g., `chore/switch-to-mailpit`)
- **Commit Messages**:
  - Match the repository's descriptive present-tense style using a clear leading verb (`Adds`, `Updates`, `Fixes`, `Integrates`, `Refactors`, `Removes`), with backticks around key identifiers only when helpful.
  - Keep the subject line concise (aim for ≤72 characters) and focused on the primary change — avoid listing every modified file or minor detail in the subject.
  - Use an optional short body (after a blank line) for secondary details or to explain *why* when not obvious from the diff.
  - Keep commits atomic: one logical change per commit.
  - Examples:
    - `Replaces Mailcatcher with Mailpit for local SMTP`
    - `Adds S3 storage client for SeaweedFS`
    - `Fixes unchecked error on Gemini client initialization`
- **Commit & Push Guardrails**:
  - Before committing, run `go fmt ./...`, `go mod tidy` (if imports/dependencies changed), and relevant tests (`go test -v ./internal/<package>/...` or `make test`).
  - Stage only files relevant to the task; never use `git add -A` blindly or commit untracked local artifacts (e.g., `.DS_Store`, `.env`, local files under `var/`).
  - Never commit automatically, push to `origin`, amend pushed commits, or force-push unless explicitly requested by the user.

## Coding Standards
- **Naming**:
  - Use camelCase for internal and PascalCase for exported members. Follow Go acronym rules (e.g., `JSONData`, not `JsonData`).
  - Use `CreateXxx` for constructor functions.
  - **Repositories**:
    - `FindBy*`: Find a single entity by an attribute.
    - `FindManyBy*`: Find many entities by an attribute.
    - `Create(entity *Entity) error` or `Create(model *models.Entity) (*Entity, error)`: Persist new entity.
    - `Update(entity *Entity) error`: Persist existing entity.
    - `Find(id uuid.UUID) (*Entity, error)`: Find a single entity by UUID.
    - Repository interfaces are named using pattern `*Repository` (e.g., `UserRepository`, `BookRepository`).
    - Repositories are structs named `Repository` if the package contains only one repository.
    - If the package contains multiple repositories, the name of the repository is formed using pattern `EntityRepository` and interfaces include a package name.
  - **REST API Handlers**:
    - Route parameters follow Echo router syntax (`:id`):
      - **GET** `/resources`: assigned handler function `index` (fetch multiple entities)
      - **GET** `/resources/:id`: assigned handler function `show` (fetch single entity)
      - **POST** `/resources`: assigned handler function `create` (create new entity)
      - **PUT** `/resources/:id`: assigned handler function `update` (amend existing entity)
      - **DELETE** `/resources/:id`: assigned handler function `destroy` (delete entity)
    - JSON API payloads follow `snake_case` naming conventions.

## Agent Instructions
- Always reuse or update existing functions, methods, and types when possible instead of creating duplicate variants.
- When writing tests, place them in `_test.go` files in the same package.
- Always use Go when writing helper scripts for agents.
- When generating fixtures and other demo data always use Stargate SG-1 theme.
- All binary files — whether generated by AI, produced by helper scripts, or built by any service — MUST always be output to the `bin/` directory. Never place compiled binaries outside of `bin/`.
- All temporary scripts generated by AI MUST be placed in `var/scripts/` if they need to reside in the project directory. Never place temporary scripts in source directories.
