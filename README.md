# Trip Service

Сервис TripGo создаёт, читает и завершает поездки. В ЛР2 сервис разделён на HTTP, сценарии, домен и инфраструктуру. Добавлены тесты, линтер, логи, трассировка и метрики. Контракт API и миграции ЛР1 сохраняются.

## Запуск

Нужны Go версии из [go.mod](go.mod), Docker, `tripgoctl` и `make`. Из корня репозитория запустите окружение ЛР2 и сервис.

```bash
tripgoctl cluster start
tripgoctl environment start
tripgoctl connect
make migrate
make run
```

[environment.toml](environment.toml) включает PostgreSQL и компоненты телеметрии. `tripgoctl environment start` создаёт локальный `.env`, а `tripgoctl connect` показывает адреса сервисов. Makefile читает [.env.example](.env.example) и подставляет поверх значения из `.env`. Если в `OTEL_RESOURCE_ATTRIBUTES` отсутствует `service.version`, сервис использует `dev`. Явно заданная версия сохраняется.

```bash
curl -fsS http://localhost:8080/health
curl -fsS http://localhost:8080/ready
```

`/health` проверяет доступность процесса. `/ready` проверяет PostgreSQL с таймаутом `DATABASE_QUERY_TIMEOUT` и возвращает `503`, если БД недоступна.

По `SIGINT` и `SIGTERM` сервис завершает HTTP-запросы, останавливает экспорт телеметрии и закрывает пул БД. Эти этапы используют общий бюджет `SHUTDOWN_TIMEOUT`. Учебное окружение останавливается командой `tripgoctl environment stop`.

## Архитектура

[cmd/trip-service](cmd/trip-service) читает конфигурацию, обрабатывает сигналы и запускает приложение. [internal/container](internal/container) создаёт реализации и связывает их через конструкторы.

| Пакет | Задача и зависимости |
|---|---|
| `internal/http` | Маршруты `chi`, проверка по OpenAPI, преобразование запросов и ответов. Использует `internal/model`, `internal/domain/trip` и сгенерированный `internal/generated`. Сценарии вызывает через собственные интерфейсы. |
| `internal/usecase/trip` | Сценарии создания, чтения и завершения. Используют `internal/domain/trip` и входные данные из `internal/model`. Хранилище, транзакции, время, генератор ID и обработчик событий передаются через интерфейсы по необходимости. |
| `internal/domain/trip` | Модель поездки, валидация, переход состояния и доменные ошибки. Домен независим от остальных слоёв. |
| `internal/repository/trip` | Преобразует строки PostgreSQL в доменную модель. Строит параметризованные запросы через `squirrel`. Для запросов использует транзакцию из `internal/infra/postgres/transaction` или пул `pgx`. |
| `internal/infra` | Пул соединений, менеджер транзакций, системные часы, генератор UUID и OpenTelemetry. Конкретные реализации подключает контейнер. |

При обработке запроса HTTP-обработчик вызывает сценарий, а тот обращается к репозиторию. На уровне импортов HTTP не зависит от пакета сценариев, репозитория и инфраструктуры. Сценарии зависят от домена и входных моделей. Конкретный репозиторий и адаптеры сценариям передаёт контейнер. Границы импортов проверяет `depguard` в [.golangci.yml](.golangci.yml).

**Интерфейс объявляет тот пакет, который его вызывает.** Например, в [контракте HTTP-обработчика создания](internal/http/trip/create/contract.go) нужен только `Execute`. В [контракте сценария создания](internal/usecase/trip/create/contract.go) перечислены только используемые им операции репозитория и транзакций. Поэтому один репозиторий может обслуживать разные сценарии, а тесты каждого пакета подменяют только необходимые зависимости.

Создание и завершение поездки записывают изменение и историю в одной транзакции `TxManager.Do`. При ошибке менеджер откатывает обе операции. Вложенный `Do` возвращает ошибку. При завершении сценарий блокирует строку через `SELECT … FOR UPDATE` перед сменой статуса. Частичный уникальный индекс PostgreSQL не даёт одному водителю иметь две активные поездки.

## HTTP API

Маршруты и схемы описаны в [OpenAPI-контракте](contracts/openapi/trip-service.openapi.yaml).

| Метод и путь | Успешный ответ |
|---|---|
| `POST /api/v1/trips` | `201 Created` и заголовок `Location` |
| `GET /api/v1/trips/{tripId}` | `200 OK` и данные поездки |
| `POST /api/v1/trips/{tripId}/finish` | `200 OK` и завершённая поездка |

Ошибки API поездок возвращаются в `application/problem+json`. Пакет `internal/http/domainerror` преобразует доменные ошибки в стабильные коды `invalid_request` (`400`), `trip_not_found` (`404`), `driver_busy` и `trip_completed` (`409`). Необработанная ошибка возвращает `500 internal_error`. Цена хранится в целых рублях.

```bash
curl -si -X POST http://localhost:8080/api/v1/trips \
  -H 'content-type: application/json' \
  -d '{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
       "driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
       "start_point":{"latitude":59.9398,"longitude":30.3146},
       "end_point":{"latitude":59.9290,"longitude":30.3626},
       "price":1450}'
```

## Конфигурация

Значения для локального запуска перечислены в [.env.example](.env.example). При прямом запуске бинарника передайте их через окружение процесса. Конфигурация проверяется при старте.

| Переменные | Назначение |
|---|---|
| `HTTP_ADDR`, `HTTP_READ_TIMEOUT`, `HTTP_READ_HEADER_TIMEOUT`, `HTTP_WRITE_TIMEOUT`, `HTTP_IDLE_TIMEOUT` | Адрес и таймауты HTTP-сервера |
| `HTTP_RESPONSE_BUFFER_BYTES`, `SHUTDOWN_TIMEOUT` | Ограничение буфера ответа и общий бюджет остановки |
| `DATABASE_URL`, `DATABASE_MAX_CONNS`, `DATABASE_MIN_CONNS`, `DATABASE_MAX_CONN_LIFETIME` | Строка подключения из `.env` и параметры пула PostgreSQL |
| `DATABASE_CONNECT_TIMEOUT`, `DATABASE_QUERY_TIMEOUT` | Таймауты подключения и запросов к БД |
| `LOG_LEVEL`, `TELEMETRY_ERROR_LOG_INTERVAL` | Уровень логов и интервал между предупреждениями об ошибках экспорта |
| `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES` | Имя сервиса и атрибуты ресурса. Нужны `service.namespace` и `deployment.environment`. Версия необязательна |
| `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_PROTOCOL` | URL коллектора и протокол `grpc` или `http/protobuf` из `.env` |
| `OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG` | Сэмплер и доля трассировки для `traceidratio` и `parentbased_traceidratio` |
| `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_METRIC_EXPORT_INTERVAL`, `OTEL_METRIC_EXPORT_TIMEOUT`, `OTEL_BSP_SCHEDULE_DELAY` | Таймауты и интервалы OTLP в миллисекундах |
| `OTEL_BSP_MAX_QUEUE_SIZE`, `OTEL_BSP_MAX_EXPORT_BATCH_SIZE` | Размер очереди спанов и размер пакета экспорта |

Таймауты HTTP, БД и остановки задаются в формате `time.Duration`, например `3s`. Переменные `IDEMPOTENCY_TTL` и `IDEMPOTENCY_CLEANUP_INTERVAL` остаются в шаблоне, сервис ЛР2 их не читает.

## Наблюдаемость

HTTP-цепочка работает в порядке `Recover → Tracing → Logging → Metrics`. В JSON-логе `slog` у запроса есть статус, шаблон маршрута, `trace_id` и `span_id`. Ожидаемые `400`, `404` и `409` записываются на уровне `INFO` с кодом API. Для серверных `5xx` добавляется безопасная диагностика ошибки.

Трейсы и метрики идут по OTLP в коллектор. В Jaeger по `trace_id` из лога можно найти HTTP-спан и вложенный PostgreSQL-спан. В Grafana Explore ищите, например, `http_server_request_duration_seconds_count` и `tripgo_trips_created_total`. В метке `http.route` используется шаблон маршрута без ID поездки. Временный сбой экспорта не блокирует HTTP-обработку.

## Проверки

`make generate` обновляет Go-код из OpenAPI и моки `gomock`. `make build` собирает бинарник в `bin/trip-service`. Состояние миграций показывает `make migrate-status`. Для `make lint` нужен `golangci-lint` 2.15.0 в `PATH`. Можно передать путь к установленному бинарнику через `GOLANGCI_LINT`.

```bash
make test
make lint
```

`make test` последовательно запускает `make test-unit` и `make test-integration` с `-race -count=2`. Unit-тесты печатают покрытие. `make test-integration` можно запускать отдельно, ему нужна доступная БД из `DATABASE_URL` и разрешение создавать схемы. Тесты PostgreSQL применяют миграции в отдельных схемах и убирают их после проверки.
