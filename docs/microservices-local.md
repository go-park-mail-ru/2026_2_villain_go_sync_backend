# Локальный запуск микросервисов

Запуск использует существующий Compose-проект с томами `postgres_data` и `minio_data`. Для работы с уже заполненной БД укажите те же имя Compose-проекта, `POSTGRES_DB` и административную роль `POSTGRES_USER`, которым принадлежат существующие таблицы и история миграций. `POSTGRES_PASSWORD` должен соответствовать этой роли в работающей БД. Для существующего MinIO используйте прежний `S3_BUCKET` и учётные данные с доступом к объектам.

Передайте переменные через окружение или явный файл для Compose. Make по умолчанию передаёт `--env-file /dev/null`.

| Переменные | Назначение |
|---|---|
| `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD` | Администратор существующей или новой БД для миграций и подключения сервисов |
| `AUTH_DB_PASSWORD`, `VACANCY_DB_PASSWORD`, `SEEKER_DB_PASSWORD`, `APPLICATION_DB_PASSWORD`, `NOTIFICATION_DB_PASSWORD` | Отдельные пароли сервисных ролей PostgreSQL |
| `JWT_PRIVATE_KEY`, `JWT_PUBLIC_KEY` | Приватный и публичный PEM-ключи одной пары RSA |
| `ACCESS_TOKEN_TTL`, `REFRESH_TOKEN_TTL` | Прежние необязательные параметры сессии |
| `MINIO_ROOT_USER`, `MINIO_ROOT_PASSWORD` | MinIO и создание bucket при первом запуске |
| `S3_REGION`, `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_KEY` | Доступ Vacancy и Seeker к существующему bucket |
| `GATEWAY_GRPC_TIMEOUT` | Необязательный таймаут вызова, по умолчанию 10 секунд |

```sh
make run COMPOSE_ENV_FILE=/path/to/backend-config
make docker-logs COMPOSE_ENV_FILE=/path/to/backend-config
make docker-stop COMPOSE_ENV_FILE=/path/to/backend-config
```

`make build` собирает сервисы и healthcheck. `make test`, `make coverage` и `make lint` проверяют весь Go-модуль. `make docker-down` оставляет именованные тома.

`migrate` ждёт PostgreSQL, применяет миграции через golang-migrate. Сервисы ждут успешного завершения этой задачи. `minio-init` проверяет доступность MinIO созданием или проверкой bucket. Vacancy и Seeker ждут успешного завершения этой задачи. Если исходная схема создана другим инструментом или миграция помечена как dirty, запуск останавливается на этапе миграций.

Перед переключением существующего стенда освободите `127.0.0.1:8080`, если его занимает прежний backend. Gateway доступен на `http://localhost:8080/api`. Существующий frontend на `http://localhost:8000` продолжает обращаться к этому адресу. gRPC-порты доступны только в сетях Compose. PostgreSQL, MinIO и мониторинг сохраняют прежние loopback-порты для локального обслуживания. Prometheus продолжает собирать Gateway через имя `backend:8080`.

Gateway подключён к сети RPC и сети мониторинга. База и MinIO находятся в отдельной сети данных. Auth пишет пользователей, Vacancy пишет вакансии и профили компаний, Seeker пишет профили и резюме, Application создаёт отклики, снимки и историю статусов. [Notification](notifications.md) хранит и доставляет уведомления. Чтение связанных таблиц разрешено там, где его требуют действующие выборки или ограничения целостности.

Для сквозной проверки отдельного тестового стенда используйте `python3 scripts/smoke-microservices.py --base-url http://localhost:8080`. Сценарий регистрирует тестовых пользователей и оставляет отклик и аватар для проверки сохранности после перезапуска.
