#!/usr/bin/env bash

set -euo pipefail

cd "$(dirname "$0")/.."

RATE="${RATE:-100}"
TOTAL=100000
DURATION=$((TOTAL / RATE))

mkdir -p perf_test/results/baseline

go run perf_test/generate_targets.go

vegeta attack \
    -format=json \
    -targets=perf_test/.runtime/create.jsonl \
    -lazy \
    -rate="${RATE}/s" \
    -duration="${DURATION}s" \
    -timeout=30s \
    -output=perf_test/.runtime/create.bin

vegeta report perf_test/.runtime/create.bin \
    | tee perf_test/results/baseline/create.txt

vegeta report -type=json perf_test/.runtime/create.bin \
    > perf_test/results/baseline/create.json

vegeta plot -title="Application creation" \
    perf_test/.runtime/create.bin \
    > perf_test/results/baseline/create.html
    
