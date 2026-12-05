.PHONY: up down migrate dev dev-api dev-redis test sqlc admin

# --- Docker stack (for machines with Docker available) ---------------------

up:
	docker compose up -d postgres redis minio mailpit
	@docker exec lunestay-postgres psql -U lunestay -tc "SELECT 1 FROM pg_database WHERE datname='lunestay_test'" | grep -q 1 || docker exec lunestay-postgres createdb -U lunestay lunestay_test

down:
	docker compose down

# --- Application -----------------------------------------------------------

migrate:
	cd apps/backend && go run ./cmd/api migrate

dev:
	pnpm exec turbo run dev & cd apps/backend && go run ./cmd/api

dev-api:
	cd apps/backend && go run ./cmd/api

# An in-memory stand-in for Redis, for developing without Docker.
dev-redis:
	cd apps/backend && go run ./cmd/devredis

test:
	cd apps/backend && go test -p 1 ./...

sqlc:
	cd apps/backend && sqlc generate

admin:
	cd apps/backend && go run ./cmd/admin $(ARGS)
