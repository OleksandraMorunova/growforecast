.PHONY: help up down logs migrate seed fresh test typecheck build ops-admin

DB_SERVICE := db
DB_USER := growforecast
DB_NAME := growforecast
MIGRATION := backend/migrations/001_initial_schema.sql

help:
	@echo "make up        Start the development stack"
	@echo "make migrate   Apply database migrations"
	@echo "make seed      Create development demo account and data"
	@echo "make fresh CONFIRM_FRESH=YES  Reset development DB, migrate, seed"
	@echo "make test      Run backend tests"
	@echo "make typecheck Run frontend type checking"
	@echo "make build     Build backend and frontend"
	@echo "make ops-admin EMAIL=you@example.com PROVIDER=google  Allowlist an Ops administrator"

up:
	docker compose up -d --build

down:
	docker compose down

logs:
	docker compose logs -f backend frontend

migrate:
	cd backend && go run ./cmd/migrate up

seed:
	cd backend && APP_ENV=development go run ./cmd/seed

fresh:
	@test "$(CONFIRM_FRESH)" = "YES" || (echo "Refusing to delete data. Re-run: make fresh CONFIRM_FRESH=YES" && exit 1)
	@test "$(APP_ENV)" != "production" || (echo "Refusing to reset a production database" && exit 1)
	docker compose exec -T $(DB_SERVICE) psql -v ON_ERROR_STOP=1 -U $(DB_USER) -d $(DB_NAME) -c "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"
	$(MAKE) migrate
	$(MAKE) seed

test:
	cd backend && go test ./...

typecheck:
	cd frontend && npm run typecheck

build:
	cd backend && go build ./cmd/api
	cd frontend && npm run build

ops-admin:
	@test -n "$(EMAIL)" || (echo "EMAIL is required" && exit 1)
	cd backend && go run ./cmd/ops-admin create --email="$(EMAIL)" --provider="$(or $(PROVIDER),google)" --name="$(NAME)"

# Application migrations only; River retains its official migrator.
migrate-status:
	cd backend && go run ./cmd/migrate status

migrate-baseline:
	cd backend && go run ./cmd/migrate baseline

migrate-create:
	@test -n "$(NAME)" || (echo "NAME is required" && exit 1)
	cd backend && go run ./cmd/migrate create "$(NAME)"

migrate-down:
	@test "$(CONFIRM_MIGRATE_DOWN)" = "YES" || (echo "Back up first; set CONFIRM_MIGRATE_DOWN=YES" && exit 1)
	cd backend && go run ./cmd/migrate -confirm-down down
