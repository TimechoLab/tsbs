# Benchmark Apache IoTDB with TSBS

Use `--format=iotdb` to generate data and queries. Load the resulting files
with `tsbs_load_iotdb` and execute queries with `tsbs_run_queries_iotdb`.
The [main guide](../README.md) covers the TSBS workloads and common flags.

| SQL dialect | Workloads | Timestamp precision |
| --- | --- | --- |
| `table` (default) | DevOps, CPU-only and IoT | `ms` (default), `us`, `ns` |
| `tree` | DevOps and CPU-only | `ms` |

## Run a small benchmark

Build the four tools from the repository root with Go 1.25 or later.
Use a **dedicated test instance**. By default, the table loader drops and
recreates the database selected by `--db-name` (`benchmark` by default).
Tree writes use paths such as `root.cpu.host_0` regardless of `--db-name`.

```bash
make generators tsbs_load_iotdb tsbs_run_queries_iotdb

# Run these examples against a local IoTDB server on port 6667.
test_script=./scripts/full_cycle_minitest/full_cycle_minitest_iotdb.sh
"$test_script" --use-case devops --scale 40 --queries 2 --db-name benchdevops
"$test_script" --use-case iot --scale 40 --queries 2 --db-name benchiot
"$test_script" --use-case devops --sql-dialect tree --scale 10 --queries 2
```

The script generates data and queries, loads the data, and runs each query
type. It uses `127.0.0.1:6667`, user `root`, password `root` and two workers.
Override these with `DATABASE_HOST`, `DATABASE_PORT`, `DATABASE_USER`,
`DATABASE_PWD` and `NUM_WORKERS`. Set `DATA_DIR` to choose the output directory.
Use a scale of at least 32 to include `cpu-max-all-32-24` in the table run.

## Run the four commands separately

This Bash example uses the default table dialect and millisecond precision.
Keep the same use case, scale, seed and time range for both generators.

```bash
workload=(--format=iotdb --use-case=devops --seed=123 --scale=40
  --timestamp-start=2016-01-01T00:00:00Z --timestamp-end=2016-01-02T01:00:00Z)
server=(--host=127.0.0.1 --port=6667 --db-name=benchdevops --workers=2)

./bin/tsbs_generate_data "${workload[@]}" --log-interval=60s --file=devops.dat
./bin/tsbs_load_iotdb "${server[@]}" --file=devops.dat
./bin/tsbs_generate_queries "${workload[@]}" --query-type=single-groupby-1-1-1 \
  --queries=100 --file=devops.queries
./bin/tsbs_run_queries_iotdb "${server[@]}" --file=devops.queries
```

For IoT, use `--use-case=iot` and an IoT query type such as `last-loc`.
For tree benchmarks, pass `--sql-dialect=tree` to all four commands.
All four accept both hyphenated and underscored flags, including
`--sql_dialect` and `--timestamp_precision`.

### Loader and runner options

| Command | Option | Behavior |
| --- | --- | --- |
| Both | `--host`, `--port`, `--user`, `--password` | The binaries default to `localhost`, `6667`, `root` and `root`. |
| Both | `--timeout` | Session opening timeout for loads or query timeout for reads, in milliseconds. The default is `0`. |
| Loader | `--do-abort-on-exist` | Stop if the named database exists. Use `--do-create-db=false` to load into an existing database. |
| Loader | `--do-load=false` | Measure input scanning without opening a database connection. |
| Loader | `--tablet-size` | In table mode, the default follows `--batch-size` (10,000). In tree mode the default is 20. Set it to 0 for tree record inserts. |
| Loader | `--store-tags` | Store static attributes in tables or tags in the tree. Enabled by default. |
| Loader | `--aligned-timeseries` | Use aligned tree writes. Enabled by default. |
| Runner | `--session-pool-size` | Share a pool of this size. The default of 0 gives each worker its own session. |
| Runner | `--print-responses` | Print results for inspection. Leave disabled for timing runs. |
| Runner | `--use-groupby` | Use the tree group-by API for single-path aggregations. |

## Timestamp precision

Match the IoTDB server's `timestamp_precision` in every command. For example,
use `--timestamp-precision=us` on a microsecond instance. The table loader
checks the server before recreating the database. The runner checks it
before executing benchmark queries.

Regenerate **both** files when changing precision or dialect. Data files
contain integer timestamps without unit markers. For example, the timestamp
`2023-03-01T00:00:00Z` becomes `1677628800000` in milliseconds,
`1677628800000000` in microseconds and `1677628800000000000` in nanoseconds.

The data generator truncates fractions smaller than one tick. Choose a
sampling interval at least as large as a tick to avoid duplicate timestamps.
Table SQL uses UTC timestamps with 3, 6 or 9 fractional digits. For a
`[start, end)` query, both bounds round up to the next representable timestamp.
On a millisecond instance, `time < 20:54:00.000334898` becomes
`time < 20:54:00.001`, which keeps the sample at `20:54:00.000`. Exact bounds
remain unchanged. The TimescaleDB generator truncates to microseconds.

## Data layout

The first field of each pseudo-CSV record distinguishes device metadata
(`0`) from a reading (`1`). For example, these two lines show a CPU reading
with a shortened set of tags.

```text
0,cpu,host_0,tag,'hostname'='host_0','region'='eu-west-1'
1,cpu,host_0,1677628800000,58,2,24,61,22,63,6,44,80,38
```

The tree loader writes the metrics below `root.cpu.host_0` and puts device
tags on the `_tags` series. The table loader creates one table per measurement.
It uses the primary device identifier as a `STRING TAG`, other static tags
as `STRING ATTRIBUTE` columns, and measurements as typed `FIELD` columns.

| Workload | Tables | Device tag |
| --- | --- | --- |
| DevOps | `cpu`, `diskio`, `disk`, `kernel`, `mem`, `net`, `nginx`, `postgresl`, `redis` | `hostname` |
| CPU-only and CPU-single data | `cpu` with ten fields or just `usage_user` | `hostname` |
| IoT | `readings` and `diagnostics` | `name` |

DevOps attributes include region, datacenter, rack, OS, architecture, team,
service, version and environment. Some tables add attributes such as disk
path or network interface. IoT attributes include fleet, driver, model,
device version, load and fuel capacities, and nominal fuel consumption.
The [schema definitions](../pkg/targets/iotdb/table_schema.go) list every
column and its type.

## Table queries

**DevOps and CPU-only** support 16 query types.

- `single-groupby-1-1-1`, `single-groupby-1-1-12`, `single-groupby-1-8-1`,
  `single-groupby-5-1-1`, `single-groupby-5-1-12`, `single-groupby-5-8-1`
- `cpu-max-all-1`, `cpu-max-all-8`, `cpu-max-all-32-24`
- `double-groupby-1`, `double-groupby-5`, `double-groupby-all`
- `groupby-orderby-limit`, `high-cpu-1`, `high-cpu-all`, `lastpoint`

**IoT** supports 13 query types.

- `last-loc`, `single-last-loc`, `low-fuel`, `high-load`, `stationary-trucks`
- `long-driving-sessions`, `long-daily-sessions`, `avg-vs-projected-fuel-consumption`
- `avg-daily-driving-duration`, `avg-daily-driving-session`, `avg-load`,
  `daily-activity`, `breakdown-frequency`

### Comparing results with TimescaleDB

Pass `--same-with-timescaledb` to the query generator or the full-cycle script
for TimescaleDB ordering and an unbounded lookback on `groupby-orderby-limit`.

| Query | Default IoTDB SQL | With the comparison flag |
| --- | --- | --- |
| `double-groupby-*` | Order by hostname, then hour | Order by hour, then hostname |
| `lastpoint` | No final sort | Order by hostname |
| `groupby-orderby-limit` | Scan the last five to six minutes, starting at a minute boundary | Scan all data before the upper bound |
| `avg-daily-driving-session` | No final sort | Order by name, then day |
| `daily-activity` | No final sort | Order by day |

For sparse samples, the bounded lookback can contain fewer than five
nonempty buckets. Use the comparison flag when this matters.
Window functions retain their internal ordering in either mode.

`avg-daily-driving-session` reports a duration in milliseconds at every
precision. A 20-minute session yields `1200000`. For `breakdown-frequency`,
IoTDB counts windows where at least half the status readings are zero.
The equivalent PostgreSQL expression is
`(count(*) FILTER (WHERE status = 0))::double precision / count(*) >= 0.5`.
The existing TimescaleDB query uses `count(status = 0)`, which also counts
non-null false values.

## Scripted runs

Set `FORMATS=iotdb` for `scripts/generate_data.sh` and
`scripts/generate_queries.sh`. Use the same `SQL_DIALECT` and
`TIMESTAMP_PRECISION` values for these scripts and the wrappers
`scripts/load/load_iotdb.sh` and `scripts/run_queries/run_queries_iotdb.sh`.
For comparison queries, set `SAME_WITH_TIMESCALEDB=true` when generating
queries and use a separate output directory for each mode.

Table filenames include the precision, for example `iotdb_table_ms-data.gz`
and `iotdb_table_us-last-loc-queries.gz`. Tree runs keep the shorter names
such as `iotdb-data.gz`. The Python helper `scripts/generate_run_script.py`
accepts `-d iotdb`, `--sql-dialect` and `--timestamp-precision`.
