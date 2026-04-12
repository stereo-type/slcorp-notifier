.PHONY: build test lint fmt vet docker-up docker-down migrate-up migrate-down check

# Сборка
build:
	go build -o bin/api ./cmd/api
	go build -o bin/worker ./cmd/worker

# Тесты
test:
	go test ./... -v -race -count=1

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
	docker-compose -f deploy/docker-compose.yml up -d

docker-down:
	docker-compose -f deploy/docker-compose.yml down

# Миграции
migrate-up:
	migrate -path migrations -database "$(DATABASE_URL)" up

migrate-down:
	migrate -path migrations -database "$(DATABASE_URL)" down
