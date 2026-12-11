# Shortcuts. Every target is a plain go or docker command; README "Run it" explains them.
# PG_PORT is the port on your machine; change it if 5432 is taken: make db-up test-integration PG_PORT=55432
PG_PORT ?= 5432
DSN ?= postgres://cils:cils@localhost:$(PG_PORT)/cils?sslmode=disable

.PHONY: test test-race run-memory demo db-up db-down pgx test-integration sql-check run-postgres

test:              ## unit and end-to-end tests, no Docker needed
	go test ./...

test-race:         ## full check before a commit: no cache, race detector, coverage
	go test -count=1 -race -cover ./...

run-memory:        ## run the service with the in-memory store, no Docker needed
	CILS_STORE_DRIVER=memory go run ./cmd/cils

demo:              ## walk through the scenarios against a running service on :8080
	bash ./scripts/demo.sh

db-up:             ## start the local Postgres
	CILS_PG_PORT=$(PG_PORT) docker compose up -d --wait

db-down:           ## stop the local Postgres and delete its data
	docker compose down -v

pgx:               ## fetch the Postgres driver once (needs internet)
	go get github.com/jackc/pgx/v5@v5.7.2 && go mod tidy

test-integration:  ## Postgres integration tests (after db-up and pgx)
	CILS_TEST_POSTGRES_DSN="$(DSN)" go test -tags "postgres integration" -count=1 -v ./internal/repository/syncstore/

sql-check:         ## run every SQL statement against Postgres via psql (no Go driver needed)
	PGURI="$(DSN)" bash ./scripts/sql_check.sh

run-postgres:      ## run the service against the local Postgres (after db-up and pgx)
	CILS_POSTGRES_DSN="$(DSN)" go run -tags postgres ./cmd/cils
