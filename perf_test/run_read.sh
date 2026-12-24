#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
source perf_test/common.sh

lock_runtime
total=$(count_applications)
[[ $total == 100000 ]] || fail "Ожидалось 100000 тестовых откликов, получено $total"
prepare_results read "${1:-}"

go run perf_test/generate_targets.go --read-only
db_psql -c 'ANALYZE;' -c 'SELECT pg_stat_statements_reset();'

vegeta attack \
    -format=json \
    -targets="$runtime/read.jsonl" \
    -redirects=0 \
    -rate=50/s \
    -duration=60s \
    -timeout=30s \
    -max-workers=100 \
    -output="$runtime/read.bin"

db_psql < perf_test/statements.sql | tee "$result_dir/read-db-stat.txt"
vegeta report "$runtime/read.bin" | tee "$result_dir/read.txt"
vegeta report -type=json "$runtime/read.bin" > "$result_dir/read.json"
vegeta plot -title="Application reading" "$runtime/read.bin" > "$result_dir/read.html"
