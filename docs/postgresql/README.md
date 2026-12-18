# Администрирование и безопасность PostgreSQL

Команды рассчитаны на запуск из корня репозитория на локальном стенде с тестовыми данными.

## 1. Окружение

PostgreSQL 17 запускается из образа `postgres:17-alpine`. Приложение написано на Go 1.26.8 по директиве в [go.mod](../../go.mod), использует pgx/v5 5.11.0 и его пул `pgxpool`. Приложение и PostgreSQL работают в отдельных контейнерах на одном хосте Docker Compose. Данные PostgreSQL хранятся в томе `postgres_data`.

| Сервис | Экземпляры на стенде | Работа с данными |
|---|---:|---|
| Gateway | 1 | Принимает HTTP на `127.0.0.1:8080`, проверяет access JWT и передаёт ID и роль пользователя по gRPC. Собственного подключения к БД нет. |
| Auth | 1 | Регистрация и чтение пользователей для входа. |
| Vacancy | 1 | Профили работодателей, каталог, создание и изменение версий вакансий, удаление вакансий и чтение справочника категорий. |
| Seeker | 1 | Профили соискателей, резюме и их структурированные разделы. |
| Application | 1 | Создание откликов и снимков резюме, выдача списков и добавление записей в историю статусов. |
| OnlineConf | 1 с профилем `onlineconf` | Хранит динамические настройки и историю в БД `onlineconf`. Проверяет ID пользователей отдельным подключением к продуктовой базе. |
| PostgreSQL | 1 | Один экземпляр обслуживает обе базы. |

Стек описан в [docker-compose.yml](../../docker-compose.yml). PostgreSQL и клиенты БД связаны сетью `data` и используют `postgres:5432`. Gateway и сервисы обмениваются запросами во внутренней сети `rpc`. Gateway доступен также в сети `default`, где у него есть псевдоним `backend`. Prometheus подключён к `rpc` и `default`.

**Расчётное допущение.** До нескольких десятков одновременных запросов к стенду, преимущественно короткие чтения и небольшие транзакции. Ответ до 1 с для обычной операции — ориентир для выбора настроек.

## 2. Сервисные роли

Четыре продуктовые роли имеют `LOGIN`, `CONNECT` к продуктовой БД и `USAGE` на `public`. Скрипт запрещает этим ролям создание баз и ролей, репликацию и обход RLS, отключает наследование и отзывает их прямое членство в других ролях. Права на объекты приведены в [db/runtime-roles.sql](../../db/runtime-roles.sql).

| Роль | Права и назначение |
|---|---|
| `hirenoon_auth` | Читает нужные поля `app_user` и вставляет только email, хеш пароля и роль. Может читать `employer_profile.user_id` для проверки наличия профиля. |
| `hirenoon_vacancy` | Читает ID и роль пользователя, а также ID и имя категории. Читает, создаёт и обновляет профиль работодателя. Читает, добавляет и удаляет технологии, культуру и привязки категорий. Выполняет CRUD вакансий и читает и добавляет версии и навыки. Ограниченное чтение откликов и истории нужно для фильтра работодателя, чтение ID снимка — для каскадного удаления. |
| `hirenoon_seeker` | Читает ID и роль пользователя для проверки профиля. Читает, создаёт и обновляет профиль, выполняет CRUD резюме, заменяет структурированные разделы и читает и сохраняет старые текстовые поля. Для проверки доступа работодателя читает только нужные ID отклика, вакансии и исходного резюме. |
| `hirenoon_application` | Читает нужные поля вакансии, её версии, профилей и резюме. Читает и добавляет отклики, статусы и снимки, может менять `application.updated_at` и запечатывать снимок через `is_sealed`. Читает и добавляет разделы снимка, для снимка категорий нужна вставка. Вызов `create_application(bigint, integer, bigint, bigint, text)` разрешён этой роли. Функция работает с правами вызывающего. Право `UPDATE(updated_at)` на `resume` и `vacancy` требуется для `FOR UPDATE` и `FOR SHARE` внутри функции. |
| `onlineconf_runtime` | Подключается к `onlineconf`. Права на рабочие таблицы и последовательности выдаются миграциями OnlineConf. Для `change_history` разрешены чтение и вставка. Управление схемой выполняет `onlineconf_migrator`. |
| Роль чтения OnlineConf в продуктовой БД | Имя задаётся в `ONLINECONF_PRODUCT_READER_DATABASE_URL`. Нужны `CONNECT`, `USAGE` на `public` и только `SELECT(user_id)` на `app_user`. Пул устанавливает `default_transaction_read_only=on`, при старте проверяются эффективные права. |

В продуктовых таблицах ключи `GENERATED AS IDENTITY` создаются через `INSERT`. Отдельные права на последовательности для четырёх ролей скрипт отзывает. Публичный доступ к диагностическим представлениям `pg_stat_statements` и их функциям чтения отозван, чтобы роль чтения OnlineConf сохраняла доступ только к `app_user.user_id`.

### Запуск

Перед запуском передайте `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD` и четыре отдельных пароля `AUTH_DB_PASSWORD`, `VACANCY_DB_PASSWORD`, `SEEKER_DB_PASSWORD`, `APPLICATION_DB_PASSWORD` через окружение. Подготовьте остальные переменные стека для JWT и S3. Для профиля OnlineConf задайте четыре DSN и секрет снимка по [инструкции OnlineConf](../onlineconf-deployment.md). Используйте отдельные пароли и храните секреты вне Git. Compose передаёт пароль сервиса как `DB_PASSWORD`, а `runtime-db-init` читает четыре пароля из окружения через `psql \getenv`. Пустые значения для переменных сервисных паролей есть в [.env.example](../../.env.example).

```bash
docker compose config -q
docker compose up -d --build --wait
# Для стенда с OnlineConf после настройки его ролей и DSN
docker compose --profile onlineconf config -q
docker compose --profile onlineconf up -d --build --wait
```

Compose ждёт готовности PostgreSQL, запускает `migrate` под `POSTGRES_USER`, затем запускает `runtime-db-init` под тем же администратором. После успешного завершения скрипта стартуют продуктовые сервисы. Отдельная цепочка `onlineconf-init` → `onlineconf-migrate` готовит базу OnlineConf. Сам OnlineConf ждёт также `runtime-db-init`. Подробности первого создания ролей OnlineConf и назначения паролей приведены в [инструкции для его БД](../../db/onlineconf/README.md).

Скрипт применяет права в транзакции под advisory lock. При повторном запуске он отзывает прежние прямые grants на базу, схему, таблицы, столбцы, последовательности и процедуры, затем выдаёт текущий набор прав. После новой миграции обновите необходимые grants в скрипте и повторите его запуск до старта приложения с новой схемой.

```bash
docker compose run --rm runtime-db-init
```

### Проверка ролей

Функция подключается к PostgreSQL по TCP с указанной ролью. Пароль вводится в приглашении `psql`. Запрещённые запросы выполняйте отдельно от разрешённых. Ожидается `permission denied`, SQLSTATE `42501`. `LIMIT 0` в негативной проверке позволяет проверить ACL без вывода строк.

```bash
role_sql() {
  docker compose exec postgres sh -ec '
    role=$1
    shift
    exec psql -X -h 127.0.0.1 -U "$role" -d "$POSTGRES_DB" -W \
      -v ON_ERROR_STOP=1 -v VERBOSITY=verbose "$@"
  ' sh "$@"
}

role_sql hirenoon_auth -c 'SELECT current_user; SELECT user_id, role FROM public.app_user LIMIT 3;'
role_sql hirenoon_auth -c 'SELECT vacancy_id FROM public.vacancy LIMIT 0;'

role_sql hirenoon_vacancy -c 'SELECT current_user; SELECT vacancy_id, employer_id FROM public.vacancy LIMIT 3;'
role_sql hirenoon_vacancy -c 'SELECT password_hash FROM public.app_user LIMIT 0;'

role_sql hirenoon_seeker -c 'SELECT current_user; SELECT resume_id, seeker_id FROM public.resume LIMIT 3;'
role_sql hirenoon_seeker -c 'SELECT password_hash FROM public.app_user LIMIT 0;'

role_sql hirenoon_application -c 'SELECT current_user; SELECT application_id, vacancy_id FROM public.application LIMIT 3;'
role_sql hirenoon_application -c 'SELECT email FROM public.app_user LIMIT 0;'
```

Для проверки ролей на рабочих соединениях используйте `pg_stat_activity` из раздела 4 во время регистрации, создания вакансии или резюме и отправки отклика. Запросы для OnlineConf приведены в [инструкции для его БД](../../db/onlineconf/README.md).

## 3. Защита от SQL-инъекций

Запросы написаны вручную. Go передаёт текст SQL и аргументы в `pgx.Query`, `QueryRow` или `Exec` отдельно. `$1`, `$2` и остальные плейсхолдеры обозначают значения. Поисковый текст не требует ручного экранирования кавычек. Пакет `listquery` удалён.

- В каталоге Vacancy `catalogPredicates` использует `strpos(lower(vh.title), lower($1))` для поиска подстроки и `v.employer_id = $4` для фильтра работодателя. Функция `listVacancies` передаёт аргументы в `tx.Query(ctx, pageQuery, pageArgs...)`. [Репозиторий Vacancy](../../internal/services/vacancy/repository/vacancy/postgres.go)
- Application выбирает между заготовками с `ASC` и `DESC`. Курсор передаёт дату и ID как параметры. `COUNT(*)` применяет фильтры без предиката курсора в той же read-only транзакции `REPEATABLE READ`. Списки соискателей используют отдельные фиксированные условия для работодателя и для вакансии. [Репозиторий Application](../../internal/services/application/repository/postgres.go), [запросы списка соискателей](../../internal/repository/applicants/postgres.go)
- Seeker передаёт текст поиска и число дней параметрами, для сортировки выбирает `listAsc` или `listDesc`. Обработчик принимает для периода только пустое значение, `all`, `week` и `month`. [Репозиторий Seeker](../../internal/services/seeker/repository/resume/postgres.go), [обработчик резюме](../../internal/services/seeker/delivery/resume/handler.go)

Gateway разбирает ID как положительные целые и разбирает границы зарплаты как числа. DTO проверяет конечность, неотрицательность, порядок границ зарплаты и допустимые значения перечислений. Пагинация проверяет лимит от 1 до 100, длину и формат курсора, положительный ID и соответствие курсора сортировке в обработчиках, поддерживающих выбор порядка. `oldest` и `newest` выбирают фиксированный вариант SQL. [Разбор фильтров](../../internal/gateway/handlers/vacancy/filters.go), [DTO вакансий](../../internal/dto/vacancy/filters.go), [пагинация](../../internal/dto/pagination)

```bash
api=http://127.0.0.1:8080
curl -sS -G "$api/api/vacancies" --data-urlencode 'query=Go'
curl -sS -G "$api/api/vacancies" --data-urlencode "query=O'Reilly"
curl -sS -G "$api/api/vacancies" --data-urlencode "query=Go' AND 'demo'='demo"
curl -sS -i -G "$api/api/vacancies" --data-urlencode 'employer_id=abc'
```

У первых трёх запросов результат определяется буквальным текстом поиска и данными стенда. Если совпадений нет, ожидается HTTP 200 с пустой выдачей. Последний запрос должен получить HTTP 400. Для сравнения возьмите слово из реально опубликованной тестовой вакансии.

## 4. Пул и сетевой доступ

Auth, Vacancy, Seeker и Application открывают по одному пулу на процесс при старте и переиспользуют его для запросов. Общие параметры заданы в [реализации пула](../../internal/repository/postgres/postgres.go).

| Параметр | Значение и причина |
|---|---|
| `MaxConns` | 10 на сервис. Верхняя граница параллельных операций одного экземпляра в общем бюджете PostgreSQL. |
| `MinConns` | 2 на сервис. Пул поддерживает небольшой запас соединений для обычных запросов после простоя. |
| Ожидание соединения | 500 мс. Tracer ограничивает контекст операции `Acquire`. Когда все соединения заняты, запрос ждёт до освобождения одного из них или истечения таймаута. После получения соединения SQL выполняется со своим контекстом. |
| `MaxConnLifetime` | 1 ч. Ограничивает возраст соединений и позволяет периодически заменять их. |
| `MaxConnIdleTime` | 5 мин. Ограничивает время жизни простаивающих соединений сверх поддерживаемого минимума. |
| Остальные параметры | В продуктовых DSN задан `sslmode=disable`, параметры пула остаются на значениях pgx, если код их явно не меняет. В частности, `HealthCheckPeriod=1m`, `MinIdleConns=0`, `MaxConnLifetimeJitter=0`. При старте пул проверяется через `Ping`. |

OnlineConf использует отдельные пулы. Основной ограничен 10 соединениями, продуктовый reader — 4, с `MinConns=0` и режимом read-only. Оба пула используют общий tracer с таймаутом ожидания 500 мс. [Основной пул OnlineConf](../../cmd/onlineconf/main.go), [пул проверки пользователей](../../internal/onlineconf/productusers/postgres.go)

Для одного экземпляра каждого сервиса верхняя граница равна **4 × 10 + 10 + 4 = 54**. При `max_connections=70` и `superuser_reserved_connections=10` остаётся **6 обычных и 10 зарезервированных** соединений. Продуктовые миграции и инициализация запускаются под администратором до рабочих сервисов. Мигратор OnlineConf и ручные клиенты тоже занимают серверные слоты. У Prometheus, Grafana, cAdvisor и node-exporter в этом Compose нет собственных подключений к PostgreSQL. При масштабировании расчёт нужно повторить на все экземпляры.

PostgreSQL слушает `listen_addresses='*'` внутри контейнера, чтобы принимать подключения в `data`. На хост опубликован только `127.0.0.1:5432`. `pg_hba.conf` требует `scram-sha-256` для Unix-сокета, IPv4/IPv6 loopback и адресов сетей, непосредственно подключённых к серверу (`samenet`). Остальные IPv4 и IPv6 подключения отклоняются. `password_encryption='scram-sha-256'` задаёт формат при назначении паролей. SCRAM аутентифицирует клиента. Продуктовый трафик внутри локального стека идёт без TLS. [Настройки PostgreSQL](../../db/postgres/hirenoon.conf), [pg_hba.conf](../../db/postgres/pg_hba.conf)

```bash
admin_sql() {
  docker compose exec -T postgres sh -ec '
    export PGPASSWORD="$POSTGRES_PASSWORD"
    exec psql -X -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 "$@"
  ' sh "$@"
}

admin_sql -c 'SHOW max_connections; SHOW superuser_reserved_connections; SHOW reserved_connections;'
admin_sql -c 'SHOW listen_addresses; SHOW hba_file; SHOW password_encryption;'
admin_sql -c 'SELECT line_number, type, address, auth_method, error FROM pg_hba_file_rules ORDER BY line_number;'
admin_sql -c "
  SELECT datname, usename, state, wait_event_type, wait_event, count(*)
  FROM pg_stat_activity
  WHERE backend_type = 'client backend'
  GROUP BY 1, 2, 3, 4, 5
  ORDER BY 1, 2, 3;"
```

Запустите серию запросов из раздела 7 и повторите запрос к `pg_stat_activity` во время нагрузки. Он показывает серверные соединения, включая простаивающие. Детерминированная проверка исчерпания клиентского пула выполняется отдельным тестом.

```bash
go test ./internal/repository/postgres -run '^TestAcquireTimeoutWithExhaustedPool$' -count=1 -v
```

Тест занимает единственное соединение в тестовом пуле и проверяет `context.DeadlineExceeded` с коротким лимитом 50 мс. После освобождения соединения SQL-операция с большей длительностью проходит. Отдельный прогон на PostgreSQL 17 занял все 10 соединений пула Auth и подтвердил ожидание около 500 мс при запросе следующего.

## 5. Таймауты

`ALTER ROLE` задаёт для четырёх продуктовых ролей `statement_timeout=3s` и `lock_timeout=1s`. В обоих пулах OnlineConf те же значения передаются в PostgreSQL при открытии каждого соединения через `pgx.ConnConfig.RuntimeParams`. Размеры пулов 10 и 4 и режим read-only продуктового подключения сохранены. После изменения роли перезапустите процессы, открывающие пулы, чтобы заменить старые сессии.

- `statement_timeout` ограничивает один SQL-оператор на сервере. Три секунды оставляют запас для запросов с несколькими связями и создания снимка резюме. При срабатывании PostgreSQL возвращает `57014` (`query_canceled`).
- `lock_timeout` ограничивает ожидание получения блокировки. Одна секунда позволяет дождаться короткой транзакции и быстро завершить запрос при более долгой блокировке. PostgreSQL возвращает `55P03` (`lock_not_available`).
- Лимит ожидания пула действует на стороне Go до выполнения SQL. В этом случае возвращается `context.DeadlineExceeded`.

Сервисы распознают коды PostgreSQL через `rpcerrors.IsPostgresTimeout` и возвращают gRPC `DeadlineExceeded`. Gateway преобразует этот код в HTTP 504. [Обработка PostgreSQL](../../internal/shared/rpcerrors/postgres.go), [преобразование в HTTP](../../internal/gateway/httputil/errors.go)

```bash
role_sql hirenoon_auth -c 'SHOW statement_timeout; SHOW lock_timeout;'
role_sql hirenoon_vacancy -c 'SHOW statement_timeout; SHOW lock_timeout;'
role_sql hirenoon_seeker -c 'SHOW statement_timeout; SHOW lock_timeout;'
role_sql hirenoon_application -c 'SHOW statement_timeout; SHOW lock_timeout;'
role_sql hirenoon_auth -c 'SELECT pg_sleep(4);'
```

Последний запрос должен прерваться примерно через 3 с с кодом `57014`. Для проверки блокировки в **первом терминале** откройте интерактивную сессию администратора.

```bash
docker compose exec postgres sh -ec '
  export PGPASSWORD="$POSTGRES_PASSWORD"
  exec psql -X -U "$POSTGRES_USER" -d "$POSTGRES_DB"
'
```

```sql
BEGIN;
LOCK TABLE public.app_user IN ACCESS EXCLUSIVE MODE;
```

Оставьте транзакцию открытой. Во **втором терминале**, где определена `role_sql`, выполните запрос. Затем можно повторить проверку через Gateway с синтетическими данными для входа.

```bash
role_sql hirenoon_auth -c 'SELECT user_id FROM public.app_user LIMIT 1;'

curl -sS -i -w '\nHTTP %{http_code}, %{time_total} s\n' \
  -H 'Content-Type: application/json' \
  --data '{"email":"check@example.com","password":"DemoPassword123"}' \
  http://127.0.0.1:8080/api/login
```

Ожидаются SQLSTATE `55P03` и HTTP 504 примерно через 1 с. В первом терминале выполните `ROLLBACK;`, чтобы снять блокировку.

## 6. Логирование и диагностика

Compose монтирует `db/postgres` как `/etc/postgresql` и запускает PostgreSQL с `config_file=/etc/postgresql/postgresql.conf`. Этот файл сначала подключает штатный файл из `PGDATA`, затем `hirenoon.conf`. Путь к HBA задаёт отдельный параметр `hba_file`. [Главный конфиг](../../db/postgres/postgresql.conf), [параметры проекта](../../db/postgres/hirenoon.conf)

| Настройка | Значение и назначение |
|---|---|
| Сборщик и формат | `logging_collector=on`, `log_destination=stderr`. Файлы в `$PGDATA/log`, шаблон `postgresql-%Y-%m-%d_%H%M%S.log`. Префикс `%m [%p]: user=%u,db=%d,app=%a,client=%h ` позволяет сопоставить время, процесс, роль, базу, приложение и клиента. |
| Ротация | `log_rotation_age=1d`, `log_rotation_size=50MB`, `log_truncate_on_rotation=off`. Файлы делятся по времени или размеру. Эти параметры сами не удаляют архивы. |
| Ошибки и медленные запросы | `log_min_messages=warning`, `log_min_error_statement=error`, `log_min_duration_statement=200ms`, `log_statement=none`, `log_lock_waits=on`. Порог 200 мс позволяет видеть операции, расходующие заметную часть целевой секунды. Логирование значений bind-параметров отключено для обычных записей и ошибок. SQL-литералы могут попадать в текст запроса. |
| `pg_stat_statements` | Загружается через `shared_preload_libraries`, `compute_query_id=on`, `pg_stat_statements.max=5000`, `pg_stat_statements.track=all`. Расширение создаёт `db/runtime-roles.sql` в продуктовой базе. Статистику читает администратор. |
| `auto_explain` | Загружается тем же параметром. Порог `200ms`, `log_analyze=on`, `log_buffers=on`, `log_timing=off`, `log_parameter_max_length=0`. План содержит фактические строки и сведения о буферах. Измерение времени каждого узла отключено для уменьшения накладных расходов. Выборка отдельно не настроена. |

```bash
admin_sql -c "
  SELECT name, current_setting(name) AS value, sourcefile, pending_restart
  FROM pg_settings
  WHERE name IN ('config_file', 'hba_file', 'logging_collector',
    'log_destination', 'log_directory', 'log_filename', 'log_rotation_age',
    'log_rotation_size', 'log_truncate_on_rotation', 'log_line_prefix',
    'log_min_messages', 'log_min_error_statement', 'log_min_duration_statement',
    'log_statement', 'log_lock_waits', 'log_parameter_max_length',
    'log_parameter_max_length_on_error', 'shared_preload_libraries', 'compute_query_id')
  OR name LIKE 'pg_stat_statements.%' OR name LIKE 'auto_explain.%'
  ORDER BY name;"

# Сначала выполните запросы приложения, затем посмотрите их накопленную статистику.
admin_sql -c "
  SELECT r.rolname, s.calls, round(s.mean_exec_time::numeric, 1) AS mean_ms,
         round(s.max_exec_time::numeric, 1) AS max_ms, left(s.query, 140) AS query
  FROM public.pg_stat_statements s
  JOIN pg_roles r ON r.oid = s.userid
  JOIN pg_database d ON d.oid = s.dbid
  WHERE d.datname = current_database()
    AND r.rolname IN ('hirenoon_auth', 'hirenoon_vacancy', 'hirenoon_seeker', 'hirenoon_application')
  ORDER BY s.calls DESC LIMIT 10;"

role_sql hirenoon_auth -c 'SELECT pg_sleep(0.3);'
role_sql hirenoon_auth -c 'SELECT pg_sleep(4);'
docker compose exec -T postgres sh -c \
  'grep -h -A 6 -E "plan:|statement timeout|duration:.*statement:" "$PGDATA"/log/*.log | tail -n 60'
```

После изменения параметров, требующих рестарта, на тестовом стенде выполните `docker compose restart postgres` и повторно проверьте значения и `pending_restart`.

### pgBadger

pgBadger 12.4 установлен в WSL. Отчёт успешно построен по реальным логам PostgreSQL.

```bash
mkdir -p /tmp/hirenoon-pglogs

docker compose exec -T postgres sh -c \
  'tar -C "$PGDATA/log" -cf - .' \
  | tar -xf - -C /tmp/hirenoon-pglogs

pgbadger \
  --format stderr \
  --prefix '%m [%p]: user=%u,db=%d,app=%a,client=%h ' \
  /tmp/hirenoon-pglogs/*.log \
  -o /tmp/hirenoon-pgbadger.html
```

В отчёте 4 зарегистрированных запроса и 2 нормализованных запроса. Среднее время выполнения — 421,5 мс, максимальное — 556 мс. Эти значения относятся к попавшим в отчёт логам, а порог записи медленных запросов влияет на выборку. Логи и HTML остаются в `/tmp` вне Git.

## 7. Мониторинг

Prometheus опрашивает endpoints каждые 15 с. Gateway и OnlineConf отдают HTTP-метрики на своих HTTP-портах, четыре gRPC-сервиса — на отдельных портах 9101–9104. cAdvisor собирает ресурсы контейнеров, node-exporter — метрики хоста. PostgreSQL представлен контейнерными метриками cAdvisor. [Цели Prometheus](../../monitoring/prometheus/prometheus.yml)

На `http://127.0.0.1:3000` откройте папку **HireNoon**, dashboard **HireNoon Monitoring** (`advlsvv`). Источник данных — Prometheus на `http://prometheus:9090` внутри Compose. [Dashboard](../../monitoring/grafana/dashboards/hirenoon.json), [провижининг Grafana](../../monitoring/grafana/provisioning)

| Панель | Метрика и агрегация | Единицы |
|---|---|---|
| Container CPU Usage | `100 × rate(container_cpu_usage_seconds_total[1m])`, сумма по контейнеру | % одного логического CPU, поэтому при использовании нескольких ядер возможны значения выше 100% |
| Container RAM Usage | `container_memory_working_set_bytes` | байты рабочего набора, с масштабированием в Grafana |
| Container Network RX | `rate(container_network_receive_bytes_total[1m])`, сумма по интерфейсам кроме `lo` | байт/с |
| Container Network TX | `rate(container_network_transmit_bytes_total[1m])`, сумма по интерфейсам кроме `lo` | байт/с |
| HTTP Request Rate | `rate(http_server_requests_total[5m])` по сервису, методу и маршруту, исключая `GET /metrics` | запросов/с для Gateway и OnlineConf |
| gRPC Request Rate | `rate(grpc_server_requests_total[5m])` по сервису и методу | RPC/с для Auth, Vacancy, Seeker и Application |

На четырёх контейнерных панелях должны быть ряды для `gateway`, `auth`, `vacancy`, `seeker`, `application`, `onlineconf` и `postgres`. Для полного набора включите профиль `onlineconf`. Панели **CPU Usage**, **Memory Usage** и **Disk Usage** показывают проценты использования ресурсов хоста по метрикам `node_cpu_seconds_total`, `node_memory_MemAvailable_bytes` / `node_memory_MemTotal_bytes`, `node_filesystem_avail_bytes` / `node_filesystem_size_bytes` соответственно.

Проверка нагрузки выполняет 80 чтений каталога с параллелизмом 8. Healthcheck создаёт измеряемые HTTP-запросы к OnlineConf и RPC к четырём сервисам. Сравните ряды до и после нагрузки.

```bash
curl -fsS 'http://127.0.0.1:8080/api/vacancies?limit=3'
seq 80 | xargs -P 8 -n 1 sh -c '
  curl -fsS -o /dev/null "http://127.0.0.1:8080/api/vacancies?limit=3&query=Go"
' sh

for pair in auth:50051 vacancy:2903 seeker:2007 application:2008; do
  service=${pair%:*}
  port=${pair#*:}
  docker compose exec -T "$service" healthcheck "127.0.0.1:$port"
done

docker compose --profile onlineconf exec -T onlineconf healthcheck http://127.0.0.1:8081/health
```

Дождитесь как минимум двух опросов Prometheus после появления новых рядов. Команды проверяют состояние целей и наличие рядов. Для вывода нужен `jq`.

```bash
prom=http://127.0.0.1:9090

curl -fsS "$prom/api/v1/targets" |
  jq -r '.data.activeTargets[] | [.labels.job, .health] | @tsv'

prom_query() {
  curl -fsS -G "$prom/api/v1/query" --data-urlencode "query=$1" |
    jq -r '.data.result[] | [(.metric.job // ""), (.metric.container_label_com_docker_compose_service // ""), .value[1]] | @tsv'
}

prom_query 'sum by (job) (rate(http_server_requests_total{route!="GET /metrics"}[5m]))'
prom_query 'sum by (job) (rate(grpc_server_requests_total[5m]))'

label=container_label_com_docker_compose_service
services='gateway|auth|vacancy|seeker|application|onlineconf|postgres'
selector="job=\"cadvisor\",$label=~\"$services\""
prom_query "100 * sum by ($label) (rate(container_cpu_usage_seconds_total{$selector}[1m]))"
prom_query "sum by ($label) (container_memory_working_set_bytes{$selector})"
for direction in receive transmit; do
  prom_query "sum by ($label) (rate(container_network_${direction}_bytes_total{$selector,interface!=\"lo\"}[1m]))"
done
```

## 8. Проверка sqlmap

10.12.2026 на локальном тестовом стенде выполнены три прогона sqlmap 1.8.4 со следующими командами.

```bash
sqlmap -u "http://localhost:8080/api/vacancies?query=Go" \
  -p query --dbms=PostgreSQL \
  --batch --level=1 --risk=1 --flush-session

sqlmap -u "http://localhost:8080/api/vacancies?employer_id=6&salary_from=100000&salary_to=200000" \
  -p employer_id,salary_from,salary_to \
  --dbms=PostgreSQL \
  --batch --level=1 --risk=1 --flush-session

sqlmap -u "http://localhost:8080/api/vacancies/2*" \
  --dbms=PostgreSQL \
  --batch --level=1 --risk=1 --flush-session
```

| Запуск | Точка входа | Указанные параметры |
|---|---|---|
| 1 | `GET /api/vacancies` | `query=Go` |
| 2 | `GET /api/vacancies` | `employer_id=6`, `salary_from=100000`, `salary_to=200000` |
| 3 | `GET /api/vacancies/2` | URI-параметр `#1*` в пути карточки с ID `2`. Его динамичность не подтверждена. |

Все три запуска завершились сообщением `all tested parameters do not appear to be injectable.` Результат ограничен фактически проверенными входами при `--level=1 --risk=1`.

[Запись проверки sqlmap](https://asciinema.org/a/ZqnFAo3LdbOxBbK0)