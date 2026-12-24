#!/usr/bin/env bash
# Общие настройки для запуска из корня репозитория.
set -euo pipefail
umask 077

runtime=perf_test/.runtime
env_file="$runtime/perf.env"
base_url=http://127.0.0.1:18080

fail() {
    echo "$*" >&2
    exit 1
}

[[ ${PERF_BASE_URL:-$base_url} == "$base_url" &&
   ${PERF_DB_CONTAINER:-villain-perf-postgres} == villain-perf-postgres ]] ||
    fail "Разрешено только изолированное окружение hirenoon-perf"

# Переменные оболочки имеют приоритет над --env-file в Compose.
docker_cmd=(env -i "PATH=$PATH" "HOME=$HOME")
if [[ ${PERF_DOCKER_SUDO:-0} == 1 ]]; then
    docker_cmd+=(sudo -n)
fi
docker_cmd+=(docker --host unix:///var/run/docker.sock)
compose=("${docker_cmd[@]}" compose --env-file "$env_file" -p hirenoon-perf
    -f docker-compose.yml -f perf_test/compose.perf.yml)

# У команд общие файлы целей и статистика PostgreSQL.
lock_runtime() {
    mkdir -p "$runtime"
    chmod 700 "$runtime"
    exec 9>"$runtime/run.lock"
    flock -n 9 || fail "Уже выполняется другая команда тестирования"
}

db_psql() {
    "${compose[@]}" exec -T postgres sh -c \
        'PGPASSWORD="$POSTGRES_PASSWORD" psql -X -P pager=off -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" "$@"' \
        sh "$@"
}

count_applications() {
    db_psql -Atc "
        SELECT COUNT(*)
        FROM application a
        JOIN vacancy v ON v.vacancy_id = a.vacancy_id
        JOIN app_user e ON e.user_id = v.employer_id
        JOIN app_user s ON s.user_id = a.seeker_id
        WHERE e.email = 'perf.employer@example.org'
          AND s.email LIKE 'perf.seeker.%@example.org';"
}

prepare_results() {
    local name=$1 file
    result_dir=${2:-}
    if [[ -z $result_dir ]]; then
        mkdir -p perf_test/results/reproduction
        result_dir=$(mktemp -d "perf_test/results/reproduction/$name.XXXXXXXX")
    else
        mkdir -p -- "$result_dir"
    fi
    for file in "$result_dir/$name".{txt,json,html} "$result_dir/$name-db-stat.txt"; do
        [[ ! -e $file && ! -L $file ]] || fail "Отчёт уже существует: $file"
    done
    echo "Каталог отчётов: $result_dir"
}
