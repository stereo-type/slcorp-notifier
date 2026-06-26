.PHONY: dev dev-api dev-worker build build-api build-worker test test-short lint fmt vet check docker-up docker-down logs logs-% recreate migrate-diff migrate-up migrate-down migrate-status docs require-air require-atlas require-golangci-lint

-include .env
export

APP_NAME ?= remarka
DOCKER_PROJECT_NAME ?= remarka
MIGRATIONS_DIR ?= file://migrations

require-air:
	@command -v air >/dev/null || (echo "air is not installed. Run: go install github.com/air-verse/air@latest" && exit 1)

require-atlas:
	@command -v atlas >/dev/null || (echo "atlas is not installed. See: https://atlasgo.io/getting-started/" && exit 1)

require-golangci-lint:
	@command -v golangci-lint >/dev/null || (echo "golangci-lint is not installed. See: https://golangci-lint.run/welcome/install/" && exit 1)

# Development
dev: docker-up dev-api

dev-api: require-air
	air -c .air.api.toml

dev-worker: require-air
	air -c .air.worker.toml

# Build
build: build-api build-worker

build-api:
	go build -o bin/api ./cmd/api

build-worker:
	go build -o bin/worker ./cmd/worker

# Quality
test:
	go test ./... -v -count=1

test-short:
	go test ./... -short -count=1

lint: require-golangci-lint
	golangci-lint run ./...

fmt:
	gofmt -w .
	@if command -v goimports >/dev/null; then goimports -w .; else echo "goimports is not installed; skipped import formatting"; fi

vet:
	go vet ./...

check: fmt vet test-short

# Docker infra
docker-up:
	docker compose up -d

docker-down:
	docker compose down

logs:
	docker compose logs -f --tail=100

logs-%:
	docker compose logs -f --tail=100 $*

recreate:
	docker compose up -d --build --force-recreate

# Migrations through Atlas + GORM provider.
# Usage: make migrate-diff name=create_tenants
migrate-diff: require-atlas
	@test -n "$(name)" || (echo "usage: make migrate-diff name=<migration_name>" && exit 1)
	atlas migrate diff "$(name)" --env gorm

migrate-up: require-atlas
	atlas migrate apply --env local

migrate-down:
	@echo "Atlas down migrations should be explicit. Create a corrective migration instead of blind rollback."

migrate-status: require-atlas
	atlas migrate status --env local

# API docs
docs:
	@echo "Generated OpenAPI: http://localhost:$${APP_SERVER_PORT:-8080}/api/openapi.yaml"
	@echo "Scalar UI: http://localhost:$${APP_SERVER_PORT:-8080}/api/docs"
