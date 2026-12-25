.DEFAULT_GOAL := help
.PHONY: help run test test-db test-integration test-coverage migrate-up migrate-status migrate-create

TEST_DB_NAME ?= linkedin_clone_test

help:
	@echo "Available commands:"
	@echo "  run              - Start the API (applies pending migrations first)"
	@echo "  test             - Run the tests; database tests are skipped unless TEST_DB_NAME is set"
	@echo "  test-db          - Create the test database with createdb"
	@echo "  test-integration - Run all tests, including those that need PostgreSQL"
	@echo "  test-coverage    - Write coverage.out and coverage.html"
	@echo "  migrate-up       - Apply all pending migrations"
	@echo "  migrate-status   - Show migration status"
	@echo "  migrate-create   - Create a new migration (interactive)"

run:
	go run ./cmd/app

test:
	go test -count=1 ./...

test-db:
	createdb $(TEST_DB_NAME)

test-integration:
	TEST_DB_NAME=$(TEST_DB_NAME) go test -count=1 ./...

test-coverage:
	go test -count=1 -coverpkg=./... -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

migrate-up:
	go run ./cmd/migrate -command=up

migrate-status:
	go run ./cmd/migrate -command=status

migrate-create:
	@read -p "Enter migration name: " name; \
	go run ./cmd/migrate -command=create -name=$$name
