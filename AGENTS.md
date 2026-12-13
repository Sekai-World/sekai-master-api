# AGENTS.md

## Purpose

This file defines collaboration boundaries, execution order, and acceptance criteria for AI/automation agents in this repository.

Before writing or moving documentation, follow the Documentation Placement
rules in the root workspace `AGENTS.md`: cross-repository knowledge belongs in
the workspace `docs/`, and repository-specific documentation belongs here in
`docs/`. Update existing documents instead of creating duplicates, never keep
copies of the same content in multiple places, and ask the user when document
ownership is unclear.

## Project Context

- Project type: Golang RESTful API using Gin.
- Authentication: OIDC Bearer Token validation.
- Authentication boundary: only admin APIs require authentication; other GET APIs are public by default.
- Query strategy:
  - Master data lives in PostgreSQL (`storage.PostgresMasterDataStore`, `docs/postgres-master-data-store.md`): compressed key-sorted record blocks, order keys, relation index postings, and list projections, all written by sync. Redis holds no master data and is not a readiness input; it may hold the optional response cache (`internal/transport/http/responsecache`, on when `CACHE_REDIS_ADDR` is set).
  - A route joins the response cache allowlist (`cachedRoutes` in `internal/transport/http/public_routes.go`) only if its response depends on nothing but its path, query, the region's stored data, the build, and time reported through `cachehint.ValidUntil`; a handler that reads the clock must report when its answer changes, with a test. A route that `edgeCacheRoutes` marks `AcrossRegions` may also read other regions' data and sync state: the cache keys it by `AllRegionsCacheRevision` (every region's status), derived from that marking by `crossRegionCachedRoutes`.
  - Data endpoints treat a region as ready for an entity when its current persisted sync status is `success` and the store holds records of that entity, or of the region when its source lacks the entity (`shared.RegionReadyForEntity`).
  - `cards` list pagination: paginate by real data order, using array index; do not rely on contiguous IDs.
  - Read paths never write: status, available-region, admin dashboard, readiness, and metrics reads, and every public read, only read the store. Only sync writes master data.
  - If a response has a top-level `releaseConditionId`, look up `releaseConditions` and expand it as `releaseCondition`; do not expose `releaseConditionId` directly.
- Database strategy:
  - PostgreSQL in every environment; SQLite support was removed. `DATABASE_DRIVER` is optional and accepts only `pgx`.
  - One `pgxpool` pool per process (`storage.OpenDB`); `database/sql` callers use its `stdlib.OpenDBFromPool` bridge (`DB.SQL`).
  - PostgreSQL-backed tests use the `internal/storage/pgtest` testcontainers harness (PostgreSQL 18 on the host Docker API); they skip locally without Docker and fail when `CI` is set.
- Migration strategy: use Goose SQL migrations; run automatic migrations on startup.
- Remote-cluster dev (STANDARD): gitignored `dev-cluster-*` mise tasks build a ko image and run it in the remote k3s test cluster next to the dev dependencies. This is the only sanctioned way to serve and test changes: `mise run dev-cluster-rebuild` to build and deploy, then `mise run dev-cluster-forward` to expose the single public-API + admin port on `http://localhost:18080`. Do NOT serve or test changes through local Docker/OrbStack app containers (`mise run dev`, `dev-split`, `dev-full`); that path is deprecated. See `.mise/lib/dev-cluster.sh` and the workspace `docs/cross-repository/remote-cluster-dev-workflow.md`. Chart `image.command` (>= 0.0.5) supports ko images (`/ko-app/api`); leaving it unset keeps production behavior unchanged.
- Local container dev stack: removed. `deploy/compose/app/` only holds the Dockerfile/entrypoint used by CI image builds; `test-docker` runs Go tests through `scripts/docker-go.sh` without compose. Do not reintroduce local app containers for serving or testing changes — use the remote-cluster workflow above.

## Agent Roles

### 1) API Agent

Responsible for HTTP routes, handlers, middleware, and response structures.

- Change scope: `cmd/api`, `internal/transport/http`.
- Must preserve:
  - Route prefix `/api/v1`.
  - Unified error response format.
  - Protected endpoints are validated only through OIDC Bearer Token authentication.
  - Non-admin GET APIs must not mount authentication middleware.
  - The admin dashboard provides a dedicated login page and must not introduce a local username/password account system.
  - `cards` query endpoints remain specialized; do not fall back to generic entity query endpoints.
  - The SSE notification endpoint `GET /api/v1/admin/master-data/events` must stay under the admin path and remain authentication-protected.

### 2) Auth Agent

Responsible for OIDC-related logic.

- Change scope: `internal/auth`, authentication middleware.
- Must preserve:
  - Do not introduce local username/password login logic.
  - Do not hardcode OIDC keys in code.
  - Control issuer/audience validation strategy through configuration.

### 3) Data Agent

Responsible for database connections, dialect compatibility, and the data access layer.

- Change scope: `internal/config`, `internal/storage`, repository layer.
- Must preserve:
  - PostgreSQL is the only database; do not reintroduce SQLite or dialect branches in repositories or migrations.
  - PostgreSQL is the only master-data store. `MASTER_DATA_STORE` is optional and accepts only `postgres`. Extend `internal/storage/master_data_store_contract_test.go` when the storage contract changes.
  - Record keys, composite keys, and the block sort key are defined in `internal/domain/masterdata` (`record_key.go`); storage code must not redefine them.
  - Do not break existing configuration names.
  - Pagination order comes from the stored order keys.
  - Keep field constraints stable for the separate `cards` basic-info and params endpoints.
  - Enrich records with direct store reads, batched per entity where a response enriches many items (`shared.PrefetchRecords`), and return the endpoint query error when required enrichment reads fail.

### 4) Environment Agent

Responsible for compose files, scripts, and developer experience.

- Change scope: `deploy/compose`, `scripts`, `Makefile`, `mise.toml`, `.mise/tasks`.
- Must preserve:
  - Support running test dependencies through the host container engine using Docker API and Docker Compose semantics.
  - Commands are idempotent and recoverable when run repeatedly.

## Execution Protocol

1. Read affected files before editing to avoid overwriting user changes.
2. Prefer small, focused changes. Do not perform unrelated refactors.
3. After each change, run at least:
   - If the change touches Go-related files such as `.go`, `go.mod`, or `go.sum`, prefer `go test ./...`.
   - If `go test ./...` is needed but the current environment has no `go` command, prefer running tests in a Docker container with cache directories mounted to avoid downloading dependencies every time.
   - When running Go commands in containers, prefer reusing Go module cache and build cache, for example by mounting `GOMODCACHE`, `GOCACHE`, or equivalent cache volumes.
   - If the change does not touch Go-related files, `go test ./...` is not required; if skipped, state that in the delivery note.
   - If the current environment cannot satisfy runtime requirements, `go test ./...` is not required; if skipped, state that in the delivery note.
   - If the change affects database schema, add a migration file. Do not run DDL directly in business code.
4. If the change touches shell scripts, check syntax with `sh -n <script>`.
   If it touches `deploy/compose/app/`, remember that Dockerfile backs the CI
   image builds in `.github/workflows/ci.yml` and `release.yml`.
5. For failures, fix only issues directly related to the current task.
6. All git commit messages must use Conventional Commits style, for example `feat(auth): add admin claim rbac` or `fix(sync): recover interrupted startup sync`.

## Security & Compliance Rules

- Do not commit real secrets, passwords, or tokens.
- Example credentials are for local development only and must be clearly documented.
- Do not log complete Bearer Tokens.

## Definition of Done

The task is done only when these conditions are met:

- If the change touches Go-related files, prefer running and passing `go test ./...`.
- If local `go` is unavailable, prefer completing `go test ./...` through a Docker container with cache directories mounted.
- If the change does not touch Go-related files, `go test ./...` is not a completion requirement, but state that in the delivery note.
- If the current environment cannot satisfy runtime requirements, `go test ./...` is not a completion requirement, but state that in the delivery note.
- Documentation, including README and env examples, matches actual behavior.
- New configuration keys are added to `.env.example`.
- The change scope is focused and easy to roll back.

## Preferred Commands

- Build and deploy the dev image to the remote test cluster: `mise run dev-cluster-rebuild`
- Forward the dev cluster API/admin port locally: `mise run dev-cluster-forward`
- Run API directly on host (no containers): `mise run run`
- Unit tests: `mise run test`
- Migrate up: `mise run migrate-up`
- Migrate down: `mise run migrate-down`

## Cross-Repository Integration (sekai-master-api → sekai-viewer-reborn)

When you change sekai-master-api code (routes, handlers, response types) that affects
the API contract, the sekai-viewer-reborn SDK (`@platform/sekai-master-api-sdk`) must
be regenerated. The full workflow is:

1. Make changes in sekai-master-api.
2. Regenerate Swagger/OpenAPI spec: `mise run swagger`.
3. Deploy the changed server to the remote test cluster and forward it: `mise run dev-cluster-rebuild`, then `mise run dev-cluster-forward`.
   Wait for the server to be ready (port-forward on `http://localhost:18080`) before proceeding.
   Do not use the deprecated local-container path (`mise run dev`).
4. In sekai-viewer-reborn, regenerate the SDK:
   `mise run update-sekai-master-api-sdk-local`
   (This calls `http://localhost:18080/docs/openapi.json` by default.)
5. Validate: `pnpm --filter @platform/sekai-master-api-sdk check` in sekai-viewer-reborn.
6. Update any apps that consume the new endpoint (e.g. `@apps/content-site`).

The SDK generator overwrites generated artifacts (`src/sdk.gen.ts`, `src/types.gen.ts`,
`src/index.ts`). Always verify the generated output matches expectations before committing.
