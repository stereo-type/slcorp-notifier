.PHONY: build test lint fmt vet docker-up docker-down migrate-up migrate-down check dev-api dev-worker swagger profile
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

# Профайлер — запустить Jaeger и открыть UI
# Jaeger покажет все HTTP и gRPC запросы с деревом спанов внутри каждого:
# SQL запросы (с текстом запроса), Redis команды, длительность каждого шага.
profile:
	docker compose up -d jaeger
	@echo "Jaeger запущен. Открываю http://localhost:16686"
	@sleep 1
	@xdg-open http://localhost:16686 2>/dev/null || open http://localhost:16686 2>/dev/null || echo "Открой в браузере: http://localhost:16686"
	@echo ""
	@echo "Как пользоваться:"
	@echo "  1. Запусти: make dev-api"
	@echo "  2. Сделай несколько запросов к API"
	@echo "  3. В Jaeger UI выбери Service: notifier-api → нажми 'Find Traces'"
	@echo "  4. Кликни на любой trace — увидишь дерево: HTTP → SQL запросы → Redis вызовы"

# Миграции
migrate-up:
	$(MIGRATE) up

migrate-down:
	$(MIGRATE) down
