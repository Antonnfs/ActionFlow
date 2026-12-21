DB_PORT ?= 5433
TEST_DB  ?= actionflow_test
TEST_DATABASE_URL ?= postgres://actionflow:actionflow@127.0.0.1:$(DB_PORT)/$(TEST_DB)?sslmode=disable

.PHONY: up down logs migrate fmt fmt-check vet test test-integration test-integration-run build check demo demo-data docs test-db e2e

## up: build and start db, run migrations, start the API on :8080
up:
	docker compose up -d --build --wait db api

## down: stop the stack, including Swagger UI (keeps the data volume; use `docker compose down -v` to wipe it)
down:
	docker compose --profile docs down

logs:
	docker compose logs -f api

## migrate: apply migrations via the one-shot migrate service
migrate:
	docker compose run --rm --build migrate

fmt:
	gofmt -w .

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	go vet ./...
	go vet -tags=integration ./tests/...
	go vet -tags=e2e ./tests/...

## test: unit and transport tests (no Docker required)
test:
	go test -race ./...

## test-db: start the Compose database and ensure the test database exists
test-db:
	docker compose up -d --wait db
	docker compose exec -T db sh -c 'psql -U "$$POSTGRES_USER" -d "$$POSTGRES_DB" -tAc "SELECT 1 FROM pg_database WHERE datname = '\''$(TEST_DB)'\''" | grep -q 1 || createdb -U "$$POSTGRES_USER" $(TEST_DB)'

## test-integration: real PostgreSQL tests against the Compose database
test-integration: test-db
	$(MAKE) test-integration-run

## test-integration-run: integration tests against an existing database
## (TEST_DATABASE_URL from the environment, or the default above); no Docker. Used by CI.
test-integration-run:
	TEST_DATABASE_URL='$(TEST_DATABASE_URL)' go test -race -count=1 -tags=integration ./tests/integration/...

build:
	CGO_ENABLED=0 go build -trimpath -o bin/actionflow ./cmd/api

## e2e: build the image, start an isolated Compose project (actionflow-e2e on ports
## 18080/19090/15433), run the black-box e2e tests and the demo against it, then
## remove that project (`down -v`). Never touches the default `actionflow` project.
e2e:
	./scripts/e2e.sh

## check: everything CI runs
check: fmt-check vet test build test-integration

demo:
	./scripts/demo.sh

## docs: start Swagger UI with working "Try it out" on http://localhost:8081 (needs `make up`)
docs:
	docker compose --profile docs up -d --wait swagger
	@echo "Swagger UI: http://localhost:$${SWAGGER_PORT:-8081}"

## demo-data: seed a fresh demo workspace and write the Swagger demo sheet to demo-data/swagger-demo.md
demo-data:
	./scripts/swagger-demo-data.sh
