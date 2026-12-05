.PHONY: up down migrate dev test sqlc

up:
	docker compose up -d postgres redis minio mailpit
	@docker exec lunestay-postgres psql -U lunestay -tc "SELECT 1 FROM pg_database WHERE datname='lunestay_test'" | grep -q 1 || docker exec lunestay-postgres createdb -U lunestay lunestay_test

down:
	docker compose down

# Stub: becomes `cd apps/backend && go run ./cmd/api migrate` in Task 3.
migrate:
	@echo "migrate: not implemented yet (added in Task 3)"

dev:
	pnpm exec turbo run dev & cd apps/backend && go run ./cmd/api

test:
	cd apps/backend && go test -p 1 ./...

sqlc:
	cd apps/backend && sqlc generate
