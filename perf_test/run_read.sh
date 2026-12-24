#!/usr/bin/env bash

set -euo pipefail

cd "$(dirname "$0")/.."

RESULT_DIR="${1:-perf_test/results/baseline}"

mkdir -p "$RESULT_DIR"

vegeta attack \
    -format=json \
    -targets=perf_test/.runtime/read.jsonl \
    -rate=50/s \
    -duration=60s \
    -timeout=30s \
    -max-workers=100 \
    -output=perf_test/.runtime/read.bin

vegeta report perf_test/.runtime/read.bin \
    | tee "$RESULT_DIR/read.txt"

vegeta report -type=json perf_test/.runtime/read.bin \
    > "$RESULT_DIR/read.json"

vegeta plot -title="Application reading" \
    perf_test/.runtime/read.bin \
    > "$RESULT_DIR/read.html"
    