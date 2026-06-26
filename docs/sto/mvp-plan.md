# Remarka MVP Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use `superpowers:subagent-driven-development` or `superpowers:executing-plans` to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** собрать MVP SaaS CRM для сервисных бизнесов, начиная с автосервисов/СТО, с сильным onboarding, заказ-нарядами, клиентами, объектами обслуживания, складом, сметами и коммуникацией с клиентом.

**Architecture:** greenfield modular monolith на Go с PostgreSQL как source of truth, GORM как основной ORM для доменной модели, Atlas как генератор versioned migrations, Kafka через outbox pattern для событий и фоновых процессов, Next.js App Router как frontend/BFF слой. Продукт проектируется vertical-first для СТО, но доменная модель не должна жестко зашивать только автомобили: `service_object` позволяет позже поддержать ремонт техники, детейлинг, шиномонтаж и другие сервисные вертикали.

**Tech Stack:** Go, GORM, Atlas, PostgreSQL, Redis, Kafka/Redpanda, MinIO/S3, Next.js App Router, TypeScript, Tailwind CSS, shadcn/ui, TanStack Query, TanStack Table, React Hook Form, Zod, OpenAPI, Docker Compose.

---

## Статус На 2026-06-26

- [x] Старый notification-service домен, API, workers, proto, SDK, ClickHouse и старые SQL migrations удалены из backend-каркаса.
- [x] Go module переименован в `remarka`.
- [x] Backend skeleton собран: API, worker, graceful shutdown, health/readiness, metrics, request logging, request ID, Huma-generated OpenAPI docs.
- [x] Инфраструктурный compose-каркас готов для PostgreSQL, Redis, Redpanda/Kafka UI, MinIO, Mailpit, Tempo и Grafana.
- [x] Dev-команды `make dev`, `make dev-api`, `make dev-worker`, `make test`, `make lint`, `make migrate-*`, `make docs` добавлены.
- [x] Hot reload backend через Air настроен для API и worker.
- [x] GORM подключен как основной ORM для будущих доменных моделей; Atlas GORM Provider подключен для генерации versioned migrations.
- [x] `go test ./...`, `go vet ./...`, `go build ./cmd/api ./cmd/worker ./cmd/atlas-provider`, `docker compose config --quiet` проходят.
- [ ] Frontend на Next.js App Router пока не создан.
- [ ] CRM domain modules (`auth`, `tenancy`, `customers`, `orders`, `estimates`, etc.) пока не созданы.


## ADR

**Контекст:** нужен MVP, похожий по базовой функциональности на RO App, но с более понятным первым запуском, меньшим friction для владельца мастерской и архитектурой, на которой можно развиваться профессионально.

**Варианты:**
- Скопировать RO App по ширине: быстро понятно рынку, но высокий риск утонуть в количестве модулей.
- Сделать узкий DVI/согласование работ: сильное УТП, но меньше ощущение полноценной CRM.
- Сделать CRM MVP с onboarding-first подходом: базовые CRM-функции плюс дифференциация через запуск за один вечер.

**Выбор:** CRM MVP с onboarding-first подходом.

**Выбор ORM и миграций:** GORM для основной доменной модели, Atlas GORM Provider для генерации SQL-миграций по Go-моделям. Ручной SQL оставляем только для инфраструктурных участков, где ORM мешает: outbox relay, advisory locks, сложные bulk/analytics queries.

**Компромиссы:**
- Simplicity vs extensibility: стартуем с modular monolith, но границы модулей проектируем так, чтобы позже вынести notification/import/billing workers.
- Speed vs engineering depth: Kafka добавляем сразу, но только через outbox и ограниченный набор событий, без микросервисной имитации.
- Vertical focus vs platform future: интерфейс и шаблоны делаем для СТО, доменную модель держим расширяемой.
- ORM convenience vs SQL control: GORM ускоряет CRUD и снижает объем ручного SQL, но миграции обязательно versioned через Atlas, а destructive changes проходят ручной review.

---

## 1. Экосистема / Инфраструктура

### Цель

Поднять локальную и production-ready основу, чтобы MVP можно было разрабатывать, тестировать, деплоить и наблюдать без ручной магии.

### Состав окружения

- [ ] `docker-compose.yml` для локального запуска backend-инфраструктуры готов частично:
  - [ ] `api` - Go backend как compose service еще не добавлен; локально запускается через `make dev-api`.
  - [ ] `web` - Next.js frontend еще не создан.
  - [x] `postgres` - основная БД.
  - [x] `redis` - cache, rate limit, short-lived locks.
  - [x] `redpanda` или `kafka` - event bus.
  - [x] `kafka-ui` - локальный UI для Kafka/Redpanda.
  - [x] `minio` - локальное S3-хранилище файлов.
  - [x] `mailpit` - локальная проверка email.
  - [x] `tempo` - локальное OTLP-хранилище traces.
  - [x] `grafana` - локальный UI для просмотра traces через Tempo.

- [ ] Базовые dev-команды готовы для backend skeleton, frontend/seed еще впереди:
  - [x] `make dev` - поднимает Docker infra и API через Air.
  - [x] `make dev-api` - hot reload API через Air.
  - [x] `make dev-worker` - hot reload worker через Air.
  - [x] `make test` - backend tests.
  - [x] `make lint` - backend lint target с guard на `golangci-lint`.
  - [x] `make migrate-up` - применить Atlas migrations.
  - [x] `make migrate-status` - показать состояние Atlas migrations.
  - [x] `make migrate-diff name=<name>` - сгенерировать migration по GORM schema diff.
  - [x] `make migrate-down` - intentionally non-destructive; предлагает corrective migration вместо blind rollback.
  - [ ] frontend lint/test commands.
  - [ ] `make seed` - демо-данные для onboarding и demo tenant.

- [ ] Конфигурация через env готова для backend skeleton, auth/CORS secrets еще впереди:
  - [x] `APP_NAME`
  - [x] `APP_ENV`
  - [x] `DOCKER_PROJECT_NAME`
  - [x] `APP_SERVER_PORT`
  - [x] `APP_POSTGRES_DSN`
  - [x] `DATABASE_URL` для Atlas.
  - [x] `APP_REDIS_ADDR`
  - [x] `APP_KAFKA_BROKERS`
  - [x] `APP_S3_ENDPOINT`
  - [x] `APP_S3_BUCKET`
  - [x] `APP_OBSERVABILITY_OTEL_ENDPOINT`
  - [x] `APP_PROFILER_ENABLED`
  - [ ] `JWT_PRIVATE_KEY`
  - [ ] `JWT_PUBLIC_KEY`
  - [ ] `CORS_ALLOWED_ORIGINS`

### Наблюдаемость

- [x] Structured logging в JSON через zap production logger.
- [x] Correlation ID для каждого HTTP-запроса.
- [x] Request logging middleware.
- [x] Health endpoints:
  - `/health/live`
  - `/health/ready`
- [x] Legacy-compatible probes:
  - `/healthz`
  - `/readyz`
- [x] Metrics endpoint `/metrics` под Prometheus.
- [ ] OpenTelemetry traces для HTTP, DB, Kafka producer/consumer. Частично готово: tracer bootstrap, HTTP wrapper, Kafka producer trace context; DB/GORM и consumer tracing еще нужно довести.
- [x] Dev profiler endpoint `/debug/profiler`.
- [x] Go runtime profiler endpoint `/debug/pprof/` для CPU/memory/goroutines.

### CI/CD

- [ ] GitHub Actions или GitLab CI pipeline:
  - backend lint.
  - backend tests.
  - frontend lint.
  - frontend typecheck.
  - frontend tests.
  - Docker image build.

- [ ] Deployment target на MVP:
  - VPS или managed Kubernetes позже.
  - На первом этапе достаточно VPS + Docker Compose + reverse proxy.
  - Production DB лучше вынести в managed PostgreSQL, если бюджет позволяет.

### Security baseline

- [ ] HTTPS через reverse proxy.
- [ ] HttpOnly secure cookies для refresh session.
- [ ] Access token short-lived.
- [ ] Password hashing через Argon2id или bcrypt с актуальными cost settings.
- [ ] Rate limit на login, registration, public approval links.
- [ ] Audit log для действий владельца, мастера и клиента по публичной ссылке.
- [ ] Tenant isolation на уровне каждого repository query.

### Инфраструктурные события Kafka

На MVP Kafka нужна не для “микросервисов”, а для надежных фоновых процессов.

- [ ] `tenant.created`
- [ ] `user.invited`
- [ ] `order.created`
- [ ] `order.status_changed`
- [ ] `estimate.sent_to_client`
- [ ] `estimate.approved_by_client`
- [ ] `file.uploaded`
- [ ] `inventory.stock_reserved`
- [ ] `notification.requested`

---

## 2. Функционал Для Разработки

### Основное УТП MVP

> CRM для СТО и сервисных мастерских, которую владелец может запустить без внедренца: мастер настройки, готовые шаблоны процессов, демо-данные, импорт из Excel, заказ-наряды, склад, сметы и согласование работ клиентом по ссылке.

### Главный пользовательский сценарий

1. Владелец регистрирует мастерскую.
2. Onboarding wizard предлагает тип бизнеса: автосервис, шиномонтаж, детейлинг, ремонт техники.
3. Система создает готовые статусы, услуги, роли и демо-заказ.
4. Владелец добавляет мастера или работает один.
5. Создает клиента и объект обслуживания.
6. Создает заказ-наряд.
7. Добавляет работы, запчасти, фото.
8. Отправляет клиенту ссылку на согласование сметы.
9. Клиент согласует.
10. Мастер переводит заказ в работу и затем в готовность.
11. Владелец видит выручку, незавершенные заказы и загрузку.

### MVP-модули

- [ ] Регистрация и вход.
- [ ] Создание tenant/мастерской.
- [ ] Onboarding wizard.
- [ ] Пользователи и роли.
- [ ] Клиенты.
- [ ] Объекты обслуживания.
- [ ] Заказы/заказ-наряды.
- [ ] Работы/услуги.
- [ ] Материалы/запчасти.
- [ ] Базовый склад.
- [ ] Сметы.
- [ ] Публичная ссылка согласования.
- [ ] Фото и файлы заказа.
- [ ] PDF-документы.
- [ ] Уведомления.
- [ ] Dashboard владельца.
- [ ] Демо-данные.
- [ ] Excel import клиентов и складских позиций.

### Не входит в MVP

- Flutter/mobile app.
- AI-диагностика.
- Loyalty program.
- Сложная интеграция с 1С.
- Marketplace запчастей.
- White-label.
- Мультифилиальность.
- Глубокий BI.
- Встроенная телефония.
- Сложный no-code workflow editor.

### Роли

- [ ] `owner`:
  - управляет настройками tenant;
  - видит финансы;
  - управляет пользователями;
  - создает и редактирует все заказы.

- [ ] `manager`:
  - работает с клиентами и заказами;
  - отправляет сметы;
  - видит склад;
  - не управляет billing и tenant settings.

- [ ] `technician`:
  - видит назначенные заказы;
  - меняет статус;
  - добавляет фото, комментарии, выполненные работы.

- [ ] `client_public`:
  - открывает заказ по secure token;
  - смотрит смету;
  - согласует или отклоняет работы;
  - оставляет комментарий.

### Базовые статусы заказа

- [ ] `new` - новая заявка.
- [ ] `diagnostics` - диагностика.
- [ ] `estimate_waiting_approval` - смета отправлена клиенту.
- [ ] `approved` - клиент согласовал.
- [ ] `in_progress` - в работе.
- [ ] `quality_check` - контроль качества.
- [ ] `ready` - готов к выдаче.
- [ ] `completed` - закрыт.
- [ ] `cancelled` - отменен.

### Onboarding как конкурентное преимущество

- [ ] Шаг 1: тип бизнеса.
- [ ] Шаг 2: название, город, телефон, рабочие часы.
- [ ] Шаг 3: выбрать шаблон workflow.
- [ ] Шаг 4: выбрать стартовый каталог услуг.
- [ ] Шаг 5: добавить сотрудников или пропустить.
- [ ] Шаг 6: импорт клиентов/склада из Excel или демо-данные.
- [ ] Шаг 7: создать первый реальный заказ.

### Метрики MVP

- [ ] Activation rate: tenant создал первый заказ в первые 24 часа.
- [ ] Time to first order: время от регистрации до первого заказа.
- [ ] Approval conversion: доля отправленных смет, которые клиент согласовал.
- [ ] Weekly active tenants.
- [ ] Orders created per tenant per week.
- [ ] Churn reasons через простую форму при отмене подписки.

---

## 3. Бек

### Архитектурный стиль

Backend стартует как modular monolith. Каждый модуль имеет свои handlers, use cases, repositories, DTO, validation и events. Межмодульные вызовы идут через use case interfaces или доменные события, а не через прямой доступ к таблицам другого модуля.

### Предлагаемая структура

```txt
backend/
  cmd/api/
  cmd/worker/
  internal/platform/config/
  internal/platform/http/
  internal/platform/postgres/
  internal/platform/redis/
  internal/platform/kafka/
  internal/platform/outbox/
  internal/platform/storage/
  internal/platform/observability/
  internal/modules/auth/
  internal/modules/tenancy/
  internal/modules/users/
  internal/modules/customers/
  internal/modules/serviceobjects/
  internal/modules/orders/
  internal/modules/catalog/
  internal/modules/inventory/
  internal/modules/estimates/
  internal/modules/files/
  internal/modules/notifications/
  internal/modules/imports/
  internal/modules/dashboard/
  migrations/
  api/openapi/
```

### ORM и миграции

- [x] Основной ORM: `gorm.io/gorm`.
- [x] PostgreSQL driver: `gorm.io/driver/postgres`.
- [x] Генерация миграций: Atlas GORM Provider.
- [ ] SQL-файлы миграций остаются в репозитории, но пишутся не вручную, а генерируются из GORM-моделей. Каталог `migrations/` создан; первая доменная migration появится после добавления GORM-моделей.
- [x] Команда `make migrate-diff name=<name>` генерирует новую migration по diff моделей.
- [x] Команда `make migrate-up` применяет versioned migrations.
- [x] Команда `make migrate-status` показывает состояние миграций.
- [x] `AutoMigrate` разрешен только для локальных spike/dev sandbox, но не для production-like окружений. В текущем каркасе `AutoMigrate` не используется.
- [ ] Все destructive changes (`DROP COLUMN`, `DROP TABLE`, изменение типа с потерей данных) проходят ручной review перед merge. Процесс зафиксирован, автоматизация review еще не добавлена.
- [ ] Для доменных CRUD repository используется GORM. Доменные repository еще не созданы.
- [x] Для outbox relay, advisory locks, health checks и сложных bulk queries можно использовать raw SQL/pgx, если GORM делает код менее явным.

Пример целевого workflow:

```bash
# 1. Изменить Go-модель GORM
# 2. Сгенерировать SQL migration через Atlas
make migrate-diff name=add_orders

# 3. Посмотреть сгенерированный SQL
# 4. Применить миграцию локально
make migrate-up

# 5. Запустить тесты
make test
```


### Базовая модель данных

- [ ] `tenants`
  - `id`
  - `name`
  - `business_type`
  - `city`
  - `phone`
  - `timezone`
  - `created_at`
  - `updated_at`

- [ ] `users`
  - `id`
  - `tenant_id`
  - `email`
  - `phone`
  - `password_hash`
  - `full_name`
  - `status`
  - `created_at`
  - `updated_at`

- [ ] `roles`
  - `id`
  - `tenant_id`
  - `code`
  - `name`

- [ ] `user_roles`
  - `user_id`
  - `role_id`

- [ ] `customers`
  - `id`
  - `tenant_id`
  - `full_name`
  - `phone`
  - `email`
  - `note`
  - `created_at`
  - `updated_at`

- [ ] `service_objects`
  - `id`
  - `tenant_id`
  - `customer_id`
  - `type`
  - `title`
  - `vin`
  - `plate_number`
  - `brand`
  - `model`
  - `year`
  - `metadata_json`
  - `created_at`
  - `updated_at`

- [ ] `orders`
  - `id`
  - `tenant_id`
  - `customer_id`
  - `service_object_id`
  - `number`
  - `status`
  - `problem_description`
  - `assigned_user_id`
  - `planned_at`
  - `completed_at`
  - `created_at`
  - `updated_at`

- [ ] `catalog_services`
  - `id`
  - `tenant_id`
  - `name`
  - `default_price`
  - `duration_minutes`
  - `is_active`

- [ ] `inventory_items`
  - `id`
  - `tenant_id`
  - `sku`
  - `name`
  - `unit`
  - `purchase_price`
  - `sale_price`
  - `stock_quantity`
  - `reserved_quantity`

- [ ] `estimates`
  - `id`
  - `tenant_id`
  - `order_id`
  - `status`
  - `total_amount`
  - `public_token_hash`
  - `expires_at`
  - `approved_at`
  - `created_at`
  - `updated_at`

- [ ] `estimate_items`
  - `id`
  - `tenant_id`
  - `estimate_id`
  - `type`
  - `title`
  - `quantity`
  - `unit_price`
  - `total_price`

- [ ] `files`
  - `id`
  - `tenant_id`
  - `order_id`
  - `storage_key`
  - `original_name`
  - `mime_type`
  - `size_bytes`
  - `created_by_user_id`
  - `created_at`

- [ ] `outbox_events`
  - `id`
  - `aggregate_type`
  - `aggregate_id`
  - `event_type`
  - `payload_json`
  - `status`
  - `created_at`
  - `published_at`

- [ ] `audit_log`
  - `id`
  - `tenant_id`
  - `actor_type`
  - `actor_id`
  - `action`
  - `entity_type`
  - `entity_id`
  - `metadata_json`
  - `created_at`

### API-first контракт

- [x] Подключить Huma-generated OpenAPI и Scalar UI для skeleton endpoints; доменные endpoints описывать через typed Huma operations до frontend-разработки.
- [ ] Сгенерировать TypeScript client для frontend.
- [ ] Все ошибки возвращать в едином формате. Частично готово: `ErrorResponse`/`APIError` DTO и JSON helpers добавлены, доменные routes еще не созданы:

```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Validation failed",
    "fields": {
      "phone": "Phone is required"
    }
  }
}
```

### Backend milestones

#### Milestone 1: Platform skeleton

- [x] HTTP server with graceful shutdown.
- [x] Config loader.
- [x] Postgres connection pool.
- [x] GORM PostgreSQL connection.
- [x] Redis connection.
- [x] Kafka producer.
- [x] Migration tooling: Atlas GORM Provider + `make migrate-*` commands.
- [x] Health checks.
- [x] Logging and request ID.
- [x] Huma-generated OpenAPI spec route `/api/openapi.yaml` and Scalar UI route `/api/docs`.

#### Milestone 2: Auth and tenancy

- [ ] Register owner.
- [ ] Create tenant during registration.
- [ ] Login.
- [ ] Refresh session.
- [ ] Logout.
- [ ] RBAC middleware.
- [ ] Tenant resolver middleware.

#### Milestone 3: Core CRM

- [ ] Customers CRUD.
- [ ] Service objects CRUD.
- [ ] Orders CRUD.
- [ ] Order status transitions.
- [ ] Assign technician.
- [ ] Audit log for order changes.

#### Milestone 4: Catalog and inventory

- [ ] Services catalog CRUD.
- [ ] Inventory item CRUD.
- [ ] Reserve stock for order/estimate.
- [ ] Release stock on cancellation.
- [ ] Basic stock movement log.

#### Milestone 5: Estimates and client approval

- [ ] Estimate create/update.
- [ ] Estimate items.
- [ ] Generate public approval token.
- [ ] Public estimate read endpoint.
- [ ] Public approve/reject endpoint.
- [ ] Emit approval events.

#### Milestone 6: Files and PDF

- [ ] Upload order files to S3/MinIO.
- [ ] Attach files to order.
- [ ] Generate estimate PDF.
- [ ] Generate act PDF.
- [ ] Secure file download.

#### Milestone 7: Notifications

- [ ] Outbox relay.
- [ ] Kafka consumer for `notification.requested`.
- [ ] Email notification adapter.
- [ ] Telegram/WhatsApp/SMS adapter interface without hard dependency on a provider.
- [ ] Notification delivery log.

#### Milestone 8: Imports and demo data

- [ ] Excel import customers.
- [ ] Excel import inventory.
- [ ] Import validation preview.
- [ ] Demo tenant seeding.
- [ ] Onboarding completion tracking.

### Backend testing

- [ ] Unit tests for use cases:
  - registration;
  - order status transitions;
  - estimate approval;
  - stock reserve/release;
  - tenant isolation checks.

- [ ] Integration tests:
  - repositories with PostgreSQL test container;
  - outbox publishing;
  - public approval flow;
  - file upload with MinIO test container.

- [ ] Contract tests:
  - OpenAPI schema validation;
  - generated TypeScript client compatibility.

---

## 4. Фронт

### Архитектурный стиль

Frontend строится как Next.js App Router приложение. UI должен быть плотным, рабочим и спокойным: CRM для ежедневной работы, а не маркетинговая витрина. shadcn/ui используется как база дизайн-системы, но компоненты копируются в проект и адаптируются под продукт.

### Предлагаемая структура

```txt
frontend/
  app/
    (auth)/
    (workspace)/
    public/
  components/
    ui/
    layout/
    forms/
    data-table/
    onboarding/
    orders/
    customers/
    inventory/
    estimates/
  features/
    auth/
    onboarding/
    customers/
    service-objects/
    orders/
    catalog/
    inventory/
    estimates/
    dashboard/
  lib/
    api/
    auth/
    permissions/
    query/
    validation/
    formatters/
  styles/
```

### Frontend stack

- [ ] Next.js App Router.
- [ ] TypeScript strict.
- [ ] Tailwind CSS.
- [ ] shadcn/ui.
- [ ] TanStack Query.
- [ ] TanStack Table.
- [ ] React Hook Form.
- [ ] Zod.
- [ ] OpenAPI-generated API client.
- [ ] Playwright.
- [ ] Vitest.
- [ ] MSW для frontend integration tests.

### Основные экраны MVP

- [ ] Login.
- [ ] Registration.
- [ ] Tenant onboarding wizard.
- [ ] Workspace layout:
  - sidebar;
  - topbar;
  - tenant switch placeholder;
  - user menu.

- [ ] Dashboard:
  - активные заказы;
  - выручка за период;
  - заказы по статусам;
  - ожидают согласования;
  - низкие остатки склада.

- [ ] Customers:
  - список;
  - поиск;
  - карточка клиента;
  - история заказов;
  - создание/редактирование.

- [ ] Service objects:
  - привязка к клиенту;
  - карточка автомобиля/объекта;
  - история обслуживания.

- [ ] Orders:
  - список заказов;
  - Kanban по статусам;
  - карточка заказа;
  - смена статуса;
  - назначение мастера;
  - фото/файлы;
  - комментарии.

- [ ] Catalog:
  - услуги;
  - цены;
  - быстрый выбор услуги в заказе.

- [ ] Inventory:
  - список запчастей/материалов;
  - остатки;
  - низкие остатки;
  - импорт из Excel.

- [ ] Estimates:
  - создание сметы из заказа;
  - добавление работ;
  - добавление материалов;
  - отправка клиенту;
  - статус согласования.

- [ ] Public estimate approval:
  - просмотр сметы без входа;
  - список работ и материалов;
  - фото;
  - итоговая сумма;
  - approve/reject;
  - комментарий клиента.

- [ ] Settings:
  - профиль мастерской;
  - сотрудники;
  - роли;
  - шаблоны статусов;
  - уведомления.

### Onboarding UX

- [ ] Первый экран после регистрации не dashboard, а wizard.
- [ ] Wizard показывает progress и следующий лучший шаг.
- [ ] Пользователь может выбрать “заполнить демо-данными”.
- [ ] После wizard система открывает демо-заказ и подсвечивает ключевые действия:
  - добавить клиента;
  - создать заказ;
  - добавить работу;
  - отправить смету.

### UI principles

- [ ] Плотные таблицы и фильтры, без больших hero-блоков внутри приложения.
- [ ] Боковое меню с основными сущностями.
- [ ] Быстрые действия через command menu позже, но не в MVP.
- [ ] Drawer для создания клиента/заказа без потери контекста.
- [ ] Dialog только для подтверждений и коротких форм.
- [ ] Empty states должны вести к действию, а не объяснять продукт длинным текстом.
- [ ] Все формы должны иметь inline validation.
- [ ] Ошибки backend показывать через field-level errors или toast, в зависимости от типа ошибки.

### Frontend milestones

#### Milestone 1: UI foundation

- [ ] Подключить Tailwind CSS.
- [ ] Добавить shadcn/ui base components:
  - button;
  - input;
  - textarea;
  - select;
  - checkbox;
  - dialog;
  - sheet;
  - dropdown-menu;
  - table;
  - tabs;
  - badge;
  - toast/sonner;
  - form.

- [ ] Создать app layout.
- [ ] Создать auth layout.
- [ ] Создать protected workspace layout.
- [ ] Настроить theme tokens.

#### Milestone 2: Auth and onboarding

- [ ] Login form.
- [ ] Registration form.
- [ ] Session bootstrap.
- [ ] Protected routes.
- [ ] Onboarding wizard.
- [ ] Demo data call-to-action.

#### Milestone 3: Core workspace

- [ ] Dashboard screen.
- [ ] Customers list and form.
- [ ] Service object card.
- [ ] Orders list.
- [ ] Order detail.
- [ ] Order status control.

#### Milestone 4: Money workflow

- [ ] Catalog services UI.
- [ ] Inventory UI.
- [ ] Estimate editor.
- [ ] Estimate send action.
- [ ] Public approval page.

#### Milestone 5: Polish for first users

- [ ] Loading skeletons.
- [ ] Empty states.
- [ ] Error boundaries.
- [ ] Responsive tablet/mobile views for technician workflows.
- [ ] PWA manifest.
- [ ] Basic offline-friendly UI for read-only order page.

### Frontend testing

- [ ] Unit/component tests:
  - money formatter;
  - phone validation;
  - order status badge;
  - estimate totals;
  - role-based navigation visibility.

- [ ] Integration tests with MSW:
  - login flow;
  - onboarding completion;
  - create customer;
  - create order;
  - create and send estimate.

- [ ] Playwright E2E:
  - owner registers tenant;
  - creates first order;
  - sends estimate;
  - public client approves estimate;
  - owner sees approved status.

---

## MVP Definition Of Done

- [ ] Новый tenant проходит onboarding без помощи разработчика.
- [ ] Владелец создает клиента, объект обслуживания и заказ.
- [ ] В заказ можно добавить работы, материалы, фото и комментарии.
- [ ] Можно сформировать смету и отправить клиенту публичную ссылку.
- [ ] Клиент может согласовать или отклонить смету без регистрации.
- [ ] Согласование меняет статус сметы и заказа.
- [ ] Склад корректно резервирует и освобождает позиции.
- [ ] События пишутся в outbox и публикуются в Kafka.
- [ ] Уведомления проходят через consumer и логируются.
- [ ] Dashboard показывает основные операционные метрики.
- [ ] Есть демо-данные для быстрого показа продукта.
- [ ] Есть автотесты для критичных backend use cases и одного полного E2E-сценария.

---

## Рекомендуемый Порядок Реализации

1. [x] Экосистема и skeleton проекта.
2. [ ] Auth, tenancy, RBAC.
3. Onboarding и demo tenant.
4. Customers и service objects.
5. Orders.
6. Catalog и inventory.
7. Estimates.
8. Public approval flow.
9. Files и PDF.
10. Outbox, Kafka, notifications.
11. Dashboard.
12. Polish, E2E, first-user readiness.
