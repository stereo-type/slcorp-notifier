.PHONY: build test lint fmt vet docker-up docker-down migrate-up migrate-down check dev-api dev-worker swagger
include .env
export

MIGRATE=MSYS_NO_PATHCONV=1 docker run --rm --network notifier_default \
	-v "$(CURDIR)/migrations:/migrations" \
	migrate/migrate:v4.18.1 \
	-path /migrations \
	-database "pgx5://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@postgres:5432/$(POSTGRES_DB)?sslmode=disable"

# Hot reload для разработки (требует: go install github.com/air-verse/air@latest)
dev-api:
	air -c .air.api.toml

dev-worker:
	air -c .air.worker.toml

# Сборка
build:
	go build -o bin/api ./cmd/api
	go build -o bin/worker ./cmd/worker

# Тесты
test:
	go test ./... -v -count=1

test-short:
	go test ./... -short -count=1

# Качество кода
lint:
	golangci-lint run ./...

fmt:
	gofmt -w .
	goimports -w .

vet:
	go vet ./...

# Всё вместе перед коммитом
check: fmt vet lint test-short

# Docker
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

# Swagger
swagger:
	swag init -g cmd/api/main.go -o docs

# Миграции
migrate-up:
	$(MIGRATE) up

migrate-down:
	$(MIGRATE) down
