# Dev Log

## 2026-02-06
Summary:
- Built initial DB schema and migrations.
- Set up docker-compose services (Postgres/PostGIS, Redis, MinIO, OpenSearch).
- Backend has minimal /health endpoint.
- Frontend is still Next.js starter.

Current state:
- Backend: `apps/backend/main.go` (no go.mod yet)
- DB: migrations in `apps/backend/db/migrations/`
- Frontend: `apps/frontend/src/app/page.tsx` (starter)

Next steps:
1. Add Go module + DB connection.
2. Create listings CRUD endpoints.
3. Replace frontend starter with real home page.

Commands:
- `docker compose up -d`
- `./run-migrations.sh`
- `pnpm dev`

next:
1. Backend foundation
Create go.mod, add config/env handling, connect to Postgres, and add a minimal REST API (health + version + DB ping).

2. Listings API (first real feature)
Add DB access layer and CRUD endpoints for listings, run migrations, and seed data.

3. Frontend scaffold
Replace the Next.js starter with a real home page, listing cards, and basic layout tied to a stubbed API.

4. Full dev environment
Wire up Docker Compose + migrations + backend server + frontend dev server and document the workflow.