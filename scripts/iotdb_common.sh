#!/bin/bash

# Shared by the IoTDB scripts so that file selection and client options agree.
configure_iotdb() {
    SQL_DIALECT=$(printf '%s' "${SQL_DIALECT:-table}" | tr '[:upper:]' '[:lower:]')
    TIMESTAMP_PRECISION=$(printf '%s' "${TIMESTAMP_PRECISION:-ms}" | tr '[:upper:]' '[:lower:]')
    case "${SQL_DIALECT}/${TIMESTAMP_PRECISION}" in
        tree/ms) IOTDB_FILE_PREFIX=iotdb ;;
        table/ms|table/us|table/ns) IOTDB_FILE_PREFIX="iotdb_table_${TIMESTAMP_PRECISION}" ;;
        *)
            echo "Invalid IoTDB dialect/precision: ${SQL_DIALECT}/${TIMESTAMP_PRECISION}. Use tree/ms or table with ms, us or ns." >&2
            exit 1
            ;;
    esac
    IOTDB_FLAGS=(--sql-dialect="${SQL_DIALECT}" --timestamp-precision="${TIMESTAMP_PRECISION}")
}

# The load and query wrappers also accept flags passed through to the binary.
parse_iotdb_options() {
    while [[ $# -gt 0 ]]; do
        case "$1" in
            -sql_dialect|--sql_dialect|--sql-dialect)
                SQL_DIALECT="${2:?Missing SQL dialect}"
                shift ;;
            -sql_dialect=*|--sql_dialect=*|--sql-dialect=*) SQL_DIALECT="${1#*=}" ;;
            -timestamp_precision|--timestamp_precision|--timestamp-precision)
                TIMESTAMP_PRECISION="${2:?Missing timestamp precision}"
                shift ;;
            -timestamp_precision=*|--timestamp_precision=*|--timestamp-precision=*) TIMESTAMP_PRECISION="${1#*=}" ;;
            *) EXTRA_ARGS="${EXTRA_ARGS:-} $1" ;;
        esac
        shift
    done
    configure_iotdb
}
