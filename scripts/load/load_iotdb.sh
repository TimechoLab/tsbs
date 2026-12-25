#!/bin/bash

source "$(dirname "$0")/../iotdb_common.sh" || exit 1
parse_iotdb_options "$@"

# Ensure loader is available
EXE_FILE_NAME=${EXE_FILE_NAME:-$(which tsbs_load_iotdb)}
if [[ -z "$EXE_FILE_NAME" ]]; then
    echo "tsbs_load_iotdb not available. It is not specified explicitly and not found in \$PATH"
    exit 1
fi

# Load parameters - common
DATA_FILE_NAME=${DATA_FILE_NAME:-${IOTDB_FILE_PREFIX}-data.gz}
DATABASE_USER=${DATABASE_USER:-root}
DATABASE_PWD=${DATABASE_PWD:-root}
DATABASE_NAME=${DATABASE_NAME:-benchmark}
DATABASE_HOST=${DATABASE_HOST:-localhost}
DATABASE_PORT=${DATABASE_PORT:-6667}

# Load parameters - IoTDB specific
ALIGNED_TIMESERIES=${ALIGNED_TIMESERIES:-true}
STORE_TAGS=${STORE_TAGS:-true}
HASH_WORKERS=${HASH_WORKERS:-false}
FLOW_CONTROL=${FLOW_CONTROL:-true}
TABLET_SIZE=${TABLET_SIZE:-""}
TIMEOUT=${TIMEOUT:-0}

EXE_DIR=${EXE_DIR:-$(dirname "$0")}
source "${EXE_DIR}/load_common.sh" || exit 1
# The shared loader enables tracing. Keep connection credentials out of the log.
set +x

TABLET_FLAG=""
if [[ -n "${TABLET_SIZE}" ]]; then
    TABLET_FLAG="--tablet-size=${TABLET_SIZE}"
fi

if [[ "${DATA_FILE}" == *.gz ]]; then
    CAT_CMD="gunzip -c"
else
    CAT_CMD="cat"
fi

${CAT_CMD} "${DATA_FILE}" | "$EXE_FILE_NAME" \
    --host="${DATABASE_HOST}" \
    --port="${DATABASE_PORT}" \
    --user="${DATABASE_USER}" \
    --password="${DATABASE_PWD}" \
    --db-name="${DATABASE_NAME}" \
    "${IOTDB_FLAGS[@]}" \
    --workers=${NUM_WORKERS} \
    --batch-size=${BATCH_SIZE} \
    --reporting-period=${REPORTING_PERIOD} \
    --do-create-db=${DO_CREATE_DB} \
    --aligned-timeseries=${ALIGNED_TIMESERIES} \
    --store-tags=${STORE_TAGS} \
    --hash-workers=${HASH_WORKERS} \
    --flow-control=${FLOW_CONTROL} \
    --timeout=${TIMEOUT} \
    ${TABLET_FLAG} \
    ${EXTRA_ARGS}
