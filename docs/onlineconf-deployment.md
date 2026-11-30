# Запуск OnlineConf

OnlineConf запускается отдельным HTTP-сервисом. Он использует собственную базу PostgreSQL и отдельную read-only роль для проверки ID пользователей в продуктовой базе. Изменения продуктовых миграций не требуются.

## Переменные окружения

| Переменная | Кому нужна |
|---|---|
| `JWT_PUBLIC_KEY` | Gateway и OnlineConf. PEM-публичный ключ для проверки access JWT RS256. |
| `JWT_PRIVATE_KEY` | Только Auth Service. |
| `ONLINECONF_URL` | Gateway, Vacancy и Application. В Compose указывает на `http://onlineconf:8081`. Пустое значение оставляет настройки по умолчанию. |
| `ONLINECONF_SNAPSHOT_SECRET` | OnlineConf, Gateway, Vacancy и Application. Отдельный секрет доступа к снимку. |
| `ONLINECONF_DATABASE_URL` | OnlineConf. DSN базы `onlineconf` под ролью `onlineconf_runtime`. |
| `ONLINECONF_PRODUCT_READER_DATABASE_URL` | OnlineConf. DSN продуктовой read-only роли. |
| `ONLINECONF_ADMIN_DATABASE_URL` | Инициализация базы и ролей. DSN администратора к БД `postgres`. |
| `ONLINECONF_MIGRATE_DATABASE_URL` | Миграции и bootstrap. DSN роли `onlineconf_migrator`. |
| `ONLINECONF_PRODUCT_DATABASE_URL`, `ONLINECONF_OWNER_USER_ID` | Однократный bootstrap первого владельца. |
| `ONLINECONF_ADDR` | Адрес standalone-сервиса, по умолчанию `:8081`. |

## Первый запуск

1. Инициализируйте роли и настройте аутентификацию PostgreSQL по [инструкции для БД](../db/onlineconf/README.md). У продуктовой read-only роли должны быть права подключения, доступа к схеме и чтения только `public.app_user.user_id`.
2. Передайте переменные через окружение или через указанный на деплое env-файл. Для DSN внутри Compose используйте адрес `postgres:5432`, если базы находятся в контейнере стека.
3. Запустите стек с профилем `onlineconf`. Compose дождётся PostgreSQL, выполнит инициализацию и миграции отдельной БД и запустит OnlineConf после продуктовых миграций.
4. После создания продуктовой учётной записи выполните `make onlineconf-admin-bootstrap` с её ID. Для команд на хосте используйте DSN, доступные с хоста. Bootstrap выполняется отдельно от старта, чтобы первый пользователь мог зарегистрироваться через Gateway. Повторный запуск стека использует сохранённого владельца.

```bash
docker compose --profile onlineconf up -d --build --wait
```

Gateway сохраняет прежний адрес для внешнего прокси. Он пересылает `/api/onlineconf/admin/*` в OnlineConf при заданном `ONLINECONF_URL`. Административный API использует access-cookie и CSRF для изменений. `GET /api/runtime-config` обслуживает Gateway. Маршруты снимка, проверки здоровья и метрик OnlineConf остаются внутри стека. Prometheus опрашивает `onlineconf:8081/metrics`, Grafana показывает серии OnlineConf на общих панелях HTTP.

Подробнее об административном API и расширенных функциях см. [OpenAPI](onlineconf.openapi.yaml) и [руководство по раскаткам и группам](onlineconf-advanced.md).

## Локальная проверка

Для standalone-запуска используйте `make onlineconf-run` с DSN, доступными с хоста. Изолированные тесты PostgreSQL и HTTP запускаются на отдельном временном контейнере.

```bash
ONLINECONF_CHECK_HTTP=1 bash db/onlineconf/checks/run.sh
```
