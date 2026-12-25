#!/bin/bash

# Exit immediately if a command exits with a non-zero status.
set -e

source "$(dirname "$0")/../iotdb_common.sh" || exit 1
parse_iotdb_options "$@"

# Ensure runner is available
EXE_FILE_NAME=${EXE_FILE_NAME:-$(which tsbs_run_queries_iotdb)}
if [[ -z "$EXE_FILE_NAME" ]]; then
    echo "tsbs_run_queries_iotdb not available. It is not specified explicitly and not found in \$PATH"
    exit 1
fi

# Queries folder
BULK_DATA_DIR=${BULK_DATA_DIR:-"/tmp/bulk_queries"}

# IoTDB connection parameters
DATABASE_HOST=${DATABASE_HOST:-"localhost"}
DATABASE_PORT=${DATABASE_PORT:-"6667"}
DATABASE_USER=${DATABASE_USER:-"root"}
DATABASE_PWD=${DATABASE_PWD:-"root"}
DATABASE_NAME=${DATABASE_NAME:-"benchmark"}
SESSION_POOL_SIZE=${SESSION_POOL_SIZE:-"0"}
PRINT_RESPONSES=${PRINT_RESPONSES:-"false"}

# How many queries would be run
MAX_QUERIES=${MAX_QUERIES:-"0"}

# How many concurrent workers would run queries
NUM_WORKERS=${NUM_WORKERS:-$(grep -c ^processor /proc/cpuinfo 2> /dev/null || echo 4)}

FILE_PATTERN="${BULK_DATA_DIR}/queries_${IOTDB_FILE_PREFIX}_*"

MATCHED_FILES=0
for FULL_DATA_FILE_NAME in "${BULK_DATA_DIR}/queries_${IOTDB_FILE_PREFIX}_"*; do
    if [ ! -f "${FULL_DATA_FILE_NAME}" ]; then
        continue
    fi

    DATA_FILE_NAME=$(basename -- "${FULL_DATA_FILE_NAME}")
    if [[ "${SQL_DIALECT}" == "tree" && "${DATA_FILE_NAME}" == queries_iotdb_table_* ]]; then
        continue
    fi

    MATCHED_FILES=$((MATCHED_FILES + 1))
    DIR=$(dirname "${FULL_DATA_FILE_NAME}")
    EXTENSION="${DATA_FILE_NAME##*.}"
    NO_EXT_DATA_FILE_NAME="${DATA_FILE_NAME%.*}"
    OUT_FULL_FILE_NAME="${DIR}/result_${NO_EXT_DATA_FILE_NAME}.out"

    if [ "${EXTENSION}" == "gz" ]; then
        GUNZIP="gunzip"
    else
        GUNZIP="cat"
    fi

    echo "Running ${DATA_FILE_NAME} (sql-dialect=${SQL_DIALECT})"
    cat "${FULL_DATA_FILE_NAME}" \
        | ${GUNZIP} \
        | "${EXE_FILE_NAME}" \
            --host="${DATABASE_HOST}" \
            --port="${DATABASE_PORT}" \
            --user="${DATABASE_USER}" \
            --password="${DATABASE_PWD}" \
            --db-name="${DATABASE_NAME}" \
            "${IOTDB_FLAGS[@]}" \
            --session-pool-size=${SESSION_POOL_SIZE} \
            --print-responses=${PRINT_RESPONSES} \
            --max-queries=${MAX_QUERIES} \
            --workers=${NUM_WORKERS} \
            ${EXTRA_ARGS} \
        | tee "${OUT_FULL_FILE_NAME}"

    # A successful tee can mask a failed table precision check. Check the
    # runner itself since --max-queries may stop the upstream readers early.
    runner_status=${PIPESTATUS[2]}
    if [[ "${runner_status}" -ne 0 ]]; then
        exit "${runner_status}"
    fi
done

if [ "${MATCHED_FILES}" -eq 0 ]; then
    echo "No query files matched ${FILE_PATTERN} for sql-dialect=${SQL_DIALECT}" >&2
    exit 1
fi
