#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
source perf_test/common.sh

RATE=${RATE:-50}
[[ $RATE =~ ^[1-9][0-9]{0,8}$ ]] || fail "RATE должен быть положительным целым числом"
lock_runtime
total=$(count_applications)
[[ $total == 0 ]] || fail "В БД уже есть отклики. Используйте supplement."
prepare_results create "${1:-${RESULT_DIR:-}}"

go run perf_test/generate_targets.go
# Vegeta округляет интервал между запросами до целых наносекунд.
duration=$((100000 * (1000000000 / RATE)))
vegeta attack \
    -format=json \
    -targets="$runtime/create.jsonl" \
    -lazy -redirects=0 \
    -rate="${RATE}/s" \
    -duration="${duration}ns" \
    -timeout=30s \
    -output="$runtime/create.bin"

vegeta report "$runtime/create.bin" | tee "$result_dir/create.txt"
vegeta report -type=json "$runtime/create.bin" > "$result_dir/create.json"
vegeta plot -title="Application creation" "$runtime/create.bin" > "$result_dir/create.html"

total=$(count_applications)
echo "Откликов в БД: $total"
