1) Проект запущен в дев режиме через air

```make dev-api```

2) Не надо процесс апи выключать и перепзапускать после изменений кода, произойдет автоматический ребилд

3) Архитектура: Clean Architecture
- DTO (запросы/ответы) в `internal/api/dto/`
- Handlers (контроллеры) в `internal/api/handler/`
- Общие структуры (например, ErrorResponse) в `internal/api/dto/common.go`
- Бизнес-логика в `internal/core/`
- Домены в `internal/domain/`
- Хранилища в `internal/storage/`
- Инфраструктура в `internal/infra/`

4) Для запуска API в dev-режиме использовать `make dev-api`, не убивать процесс вручную — air обеспечивает hot-reload.
