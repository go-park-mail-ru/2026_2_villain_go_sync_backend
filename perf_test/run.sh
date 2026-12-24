#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
source perf_test/common.sh

generate_env() {
    local minio_password service password
    openssl genrsa -out "$runtime/private.pem" 2048
    openssl pkey -in "$runtime/private.pem" -pubout -out "$runtime/public.pem"
    minio_password=$(openssl rand -hex 16)
    password=$(openssl rand -hex 16)
    printf 'Aa1!%s\n' "$password" > "$runtime/user.password"

    {
        echo 'POSTGRES_DB=hirenoon_perf'
        echo 'POSTGRES_USER=perf'
        for service in POSTGRES AUTH_DB SEEKER_DB APPLICATION_DB NOTIFICATION_DB VACANCY_DB; do
            password=$(openssl rand -hex 16)
            echo "${service}_PASSWORD=$password"
        done
        echo 'MINIO_ROOT_USER=perfminio'
        echo "MINIO_ROOT_PASSWORD=$minio_password"
        echo 'S3_REGION=us-east-1'
        echo 'S3_BUCKET=hirenoon-perf'
        echo 'S3_ACCESS_KEY=perfminio'
        echo "S3_SECRET_KEY=$minio_password"
        # Даже 100 000 недостающих пар при 10 RPS укладываются в 4 часа.
        echo 'ACCESS_TOKEN_TTL=4h'
        echo 'REFRESH_TOKEN_TTL=24h'
        printf "JWT_PRIVATE_KEY='%s'\n" "$(< "$runtime/private.pem")"
        printf "JWT_PUBLIC_KEY='%s'\n" "$(< "$runtime/public.pem")"
    } > "$env_file"
}

case "${1:-}" in
    prepare)
        lock_runtime
        volumes=$("${docker_cmd[@]}" volume ls --filter name=hirenoon-perf_postgres_data --format '{{.Name}}')
        if grep -Fxq hirenoon-perf_postgres_data <<< "$volumes"; then
            fail "Тестовая БД уже существует. Повторное заполнение запрещено."
        fi
        chmod 755 db/postgres
        chmod 644 db/postgres/*.conf db/runtime-roles.sql
        generate_env
        "${compose[@]}" config --quiet
        "${compose[@]}" up -d --build --wait gateway

        printf '{"email":"perf.employer@example.org","password":"%s","role":"employer"}' \
            "$(< "$runtime/user.password")" |
            curl -qfsS --noproxy '*' -o /dev/null -H 'Content-Type: application/json' \
                --data-binary @- "$base_url/api/register"
        db_psql < perf_test/seed.sql
        ;;
    create)
        exec ./perf_test/run_create.sh "${2:-}"
        ;;
    supplement)
        lock_runtime
        go run perf_test/generate_targets.go --missing-only
        missing=$(wc -l < "$runtime/missing.jsonl")
        if (( missing == 0 )); then
            total=$(count_applications)
            [[ $total == 100000 ]] || fail "Проверьте подготовку данных. Найдено откликов: $total"
            echo "Все 100000 откликов уже в БД"
            exit 0
        fi

        prepare_results create-supplement "${2:-}"
        vegeta attack -format=json -targets="$runtime/missing.jsonl" -lazy \
            -redirects=0 -rate=10/s -duration="$((missing * 100))ms" \
            -output="$runtime/missing.bin"
        vegeta report "$runtime/missing.bin" | tee "$result_dir/create-supplement.txt"
        total=$(count_applications)
        echo "Откликов в БД: $total"
        [[ $total == 100000 ]] || fail "Остались пропуски. Повторите supplement."
        ;;
    read)
        exec ./perf_test/run_read.sh "${2:-}"
        ;;
    stop)
        "${compose[@]}" stop
        ;;
    *)
        fail "Usage: $0 {prepare|create|supplement|read|stop} [result_dir]"
        ;;
esac
