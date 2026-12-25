#!/bin/bash
# Full-cycle end-to-end minitest for Apache IoTDB (tree or table model):
# - 1) data and query generation
# - 2) data loading/insertion
# - 3) query execution
#
# Usage (defaults to table model):
#   ./full_cycle_minitest_iotdb.sh -use_case cpu-only
#   ./full_cycle_minitest_iotdb.sh -use_case devops
#   ./full_cycle_minitest_iotdb.sh -use_case iot --timestamp-precision us
#   ./full_cycle_minitest_iotdb.sh -sql_dialect tree -use_case cpu-only

set -euo pipefail

source "$(dirname "$0")/../iotdb_common.sh"
USE_CASE=${USE_CASE:-"cpu-only"}
SCALE=${SCALE:-"10"}
SEED=${SEED:-"123"}
TS_START=${TS_START:-"2016-01-01T00:00:00Z"}
TS_END=${TS_END:-"2016-01-02T01:00:00Z"}
LOG_INTERVAL=${LOG_INTERVAL:-"60s"}
MAX_QUERIES=${MAX_QUERIES:-"10"}
NUM_WORKERS=${NUM_WORKERS:-"2"}
DATABASE_HOST=${DATABASE_HOST:-"127.0.0.1"}
DATABASE_PORT=${DATABASE_PORT:-"6667"}
DATABASE_USER=${DATABASE_USER:-"root"}
DATABASE_PWD=${DATABASE_PWD:-"root"}
DATABASE_NAME=${DATABASE_NAME:-"benchmark"}
SAME_WITH_TIMESCALEDB=${SAME_WITH_TIMESCALEDB:-"false"}
BIN_DIR=${BIN_DIR:-"$(cd "$(dirname "$0")/../.." && pwd)/bin"}

while [[ $# -gt 0 ]]; do
    case "$1" in
        -sql_dialect|--sql_dialect|--sql-dialect)
            SQL_DIALECT="$2"
            shift 2
            ;;
        -sql_dialect=*|--sql_dialect=*|--sql-dialect=*)
            SQL_DIALECT="${1#*=}"
            shift
            ;;
        -timestamp_precision|--timestamp_precision|--timestamp-precision)
            TIMESTAMP_PRECISION="$2"
            shift 2
            ;;
        -timestamp_precision=*|--timestamp_precision=*|--timestamp-precision=*)
            TIMESTAMP_PRECISION="${1#*=}"
            shift
            ;;
        -same_with_timescaledb|--same_with_timescaledb|--same-with-timescaledb)
            SAME_WITH_TIMESCALEDB="true"
            shift
            ;;
        -same_with_timescaledb=*|--same_with_timescaledb=*|--same-with-timescaledb=*)
            SAME_WITH_TIMESCALEDB="${1#*=}"
            shift
            ;;
        -use_case|--use_case|--use-case)
            USE_CASE="$2"
            shift 2
            ;;
        -scale|--scale)
            SCALE="$2"
            shift 2
            ;;
        -queries|--queries)
            MAX_QUERIES="$2"
            shift 2
            ;;
        -db_name|--db_name|--db-name)
            DATABASE_NAME="$2"
            shift 2
            ;;
        *)
            echo "Unknown option: $1"
            exit 1
            ;;
    esac
done

configure_iotdb
if [[ "${SQL_DIALECT}" == "table" ]]; then
    DATA_DIR=${DATA_DIR:-"${TMPDIR:-/tmp}/bulk_data_${IOTDB_FILE_PREFIX}_${USE_CASE}"}
else
    DATA_DIR=${DATA_DIR:-"${TMPDIR:-/tmp}/bulk_data_iotdb_tree_${USE_CASE}"}
fi
mkdir -p "${DATA_DIR}"

echo "=== Phase 1: Generating data (use-case=${USE_CASE}, scale=${SCALE}, dialect=${SQL_DIALECT}, precision=${TIMESTAMP_PRECISION}) ==="
"${BIN_DIR}/tsbs_generate_data" \
    --format iotdb \
    "${IOTDB_FLAGS[@]}" \
    --use-case "${USE_CASE}" \
    --scale "${SCALE}" \
    --seed "${SEED}" \
    --timestamp-start "${TS_START}" \
    --timestamp-end "${TS_END}" \
    --log-interval "${LOG_INTERVAL}" \
    --file "${DATA_DIR}/iotdb_data"

if [[ "${USE_CASE}" == "iot" ]]; then
    QUERY_TYPES=(
        last-loc
        single-last-loc
        low-fuel
        high-load
        stationary-trucks
        long-driving-sessions
        long-daily-sessions
        avg-vs-projected-fuel-consumption
        avg-daily-driving-duration
        avg-daily-driving-session
        avg-load
        daily-activity
        breakdown-frequency
    )
elif [[ "${SQL_DIALECT}" == "tree" ]]; then
    QUERY_TYPES=(
        single-groupby-1-1-1
        single-groupby-1-1-12
        cpu-max-all-1
        cpu-max-all-8
        double-groupby-1
        double-groupby-5
        double-groupby-all
        groupby-orderby-limit
        high-cpu-1
        high-cpu-all
        lastpoint
    )
else
    QUERY_TYPES=(
        single-groupby-1-1-1
        single-groupby-1-1-12
        single-groupby-1-8-1
        single-groupby-5-1-1
        single-groupby-5-1-12
        single-groupby-5-8-1
        cpu-max-all-1
        cpu-max-all-8
        double-groupby-1
        double-groupby-5
        double-groupby-all
        groupby-orderby-limit
        high-cpu-1
        high-cpu-all
        lastpoint
    )
    if [[ "${SCALE}" -ge 32 ]]; then
        QUERY_TYPES+=(cpu-max-all-32-24)
    fi
fi

echo "=== Phase 2: Generating queries (${#QUERY_TYPES[@]} query types) ==="
for qt in "${QUERY_TYPES[@]}"; do
    "${BIN_DIR}/tsbs_generate_queries" \
        --format iotdb \
        "${IOTDB_FLAGS[@]}" \
        --same-with-timescaledb="${SAME_WITH_TIMESCALEDB}" \
        --use-case "${USE_CASE}" \
        --scale "${SCALE}" \
        --seed "${SEED}" \
        --timestamp-start "${TS_START}" \
        --timestamp-end "${TS_END}" \
        --queries "${MAX_QUERIES}" \
        --query-type "${qt}" \
        --file "${DATA_DIR}/iotdb_query_${qt}"
done

echo "=== Phase 3: Loading data into IoTDB (${DATABASE_HOST}:${DATABASE_PORT}, dialect=${SQL_DIALECT}, precision=${TIMESTAMP_PRECISION}) ==="
"${BIN_DIR}/tsbs_load_iotdb" \
    --host "${DATABASE_HOST}" \
    --port "${DATABASE_PORT}" \
    --user "${DATABASE_USER}" \
    --password "${DATABASE_PWD}" \
    --db-name "${DATABASE_NAME}" \
    "${IOTDB_FLAGS[@]}" \
    --workers "${NUM_WORKERS}" \
    --file "${DATA_DIR}/iotdb_data"

echo "=== Phase 4: Running all queries (${#QUERY_TYPES[@]} query types) ==="
for qt in "${QUERY_TYPES[@]}"; do
    echo "--- Running query type: ${qt} ---"
    "${BIN_DIR}/tsbs_run_queries_iotdb" \
        --host "${DATABASE_HOST}" \
        --port "${DATABASE_PORT}" \
        --user "${DATABASE_USER}" \
        --password "${DATABASE_PWD}" \
        --db-name "${DATABASE_NAME}" \
        "${IOTDB_FLAGS[@]}" \
        --workers "${NUM_WORKERS}" \
        --max-queries "${MAX_QUERIES}" \
        --file "${DATA_DIR}/iotdb_query_${qt}"
done

echo "=== Full-cycle IoTDB (${SQL_DIALECT} / ${USE_CASE}) minitest PASSED ==="
