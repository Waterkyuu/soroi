# Query stress visualization with Bubble Tea

[简体中文](bubbletea.zh-CN.md)

The [terminal stress console](../examples/bubbletea/) runs soroi against a
materialized dataset and visualizes cache reuse, source work, resource limits,
and failures. Bubble Tea owns the display loop; soroi owns query state and loads.

## Running the console

The independent example module requires Go 1.26 or later and uses the repository
checkout through `replace`. The core library continues to support Go 1.22.
No database, Redis server, or credentials are required.

```sh
git clone https://github.com/Waterkyuu/soroi.git
cd soroi/examples/bubbletea
go run .
```

The default view describes the current operation and data behavior in two muted
sentences below the scenario title. It shows two relevant
measurements, with one throughput chart. Press `d` for the full comparison and
diagnostics, or press it again to return. The guided view with the Go gopher
uses at least 116 columns by 24 rows; details need 76 columns by 33 rows.
Press `a` to generate
1,000,000 records, each with 256 immutable payload bytes, and run all nine
scenarios with 64 concurrent callers. The payload occupies about 244 MiB before
record headers, cache entries, and runtime overhead. Narrow windows show compact
guidance; resizing restores the guided layout and blue Go gopher.

## Usage

### Select and run scenarios

Use `j`/`k` or arrow keys to select a scenario. Enter, space, or `r` starts it.
The same keys stop an active run and drain admitted operations. `q` or ctrl+c
cancels active work and exits after the run returns.
The `d` key changes presentation without starting, stopping, or resetting a run.

Each scenario owns a separate Client. Cold scan and LRU churn traverse the
source keyspace through a bounded cache; warm cache preloads its working set.
Other scenarios demonstrate one-key flight sharing, MaxAge and idle GC,
failure/retry/retention/recovery, Executor overload, Batcher callbacks, and local
Set/Update/invalidation. The dataset is shared and immutable across scenarios.

### Switch languages

The console starts in Simplified Chinese. Press `l` to switch between Chinese
and English, including scenario names, guidance, measurements, and controls.
Switching language preserves the active workload, measurements, and charts.

The example uses `github.com/waterkyuu/go-intl` v0.2.0. Translations are embedded
from `examples/bubbletea/locales/en.json` and `zh-CN.json`, loaded with
`intl.LoadFS`, and compiled once per dashboard with `intl.New`. English is the
fallback language. Each nested scenario object groups its `title`, `activity`,
and `watch` text. Both JSON catalogs must define the same keys; named message
arguments are formatted through the selected `intl.Locale`. JSON reports retain
their stable English scenario names regardless of the display language.

The Chinese overview uses everyday labels such as actual data loads and records
in cache. Counts use Chinese ten-thousand and hundred-million units, for example
`480万`; speed is shown as `每秒 480万次`. The English view uses compact counts
with `operations/s`. Display magnitudes are rounded; JSON reports preserve the
original numeric counters.

### Save an automated run

`-auto` starts the suite without keyboard input. `-report` writes configuration
and per-phase numeric results to JSON after completion. The parent directory
must exist. This run uses 128 caller loops and eight seconds per scenario:

```sh
go run . -auto -records 1000000 -payload 256 -workers 128 \
  -capacity 16384 -phase-duration 8s -report /tmp/soroi-stress.json
```

The completed table remains visible for two seconds before exit. Phase duration
controls admission; elapsed time includes draining admitted work. Preparation
occurs before phase timing, on a background command, so the UI remains responsive.

### Use a finite verification workload

`-headless` runs the same engine without rendering. A positive `-requests`
replaces duration-based admission with an exact number of operations per phase:

```sh
go run . -headless -records 128 -payload 32 -workers 4 -capacity 8 \
  -requests 128 -report /tmp/soroi-smoke.json
python3 -c 'import json; r=json.load(open("/tmp/soroi-smoke.json")); print(r["Complete"], len(r["Phases"]), [p["Completed"] for p in r["Phases"]])'
```

Expected final output:

```text
True 9 [128, 128, 128, 128, 128, 128, 128, 128, 128]
```

The first command also prints the complete JSON report. Small finite runs do not
guarantee timer expiration or overload. Failure injection stays enabled for the
entire finite recovery scenario to keep its assertions independent of wall time.

## Configuration

The [example README](../examples/bubbletea/) lists every flag and
scenario. Defaults are 1,000,000 records, 256 payload bytes, 64 workers, six
seconds per phase, 16,384 bounded-cache entries, and a 2 ms simulated source delay.
Workers must be 1..4096. Source delay must be 0..1s. Payload plus a conservative
record-header allowance is limited to 1 GiB; cache/runtime memory is additional.

## Metric contracts

| Metric | Meaning |
| --- | --- |
| Hits, misses, hit ratio | Actual fresh Fetch decisions from `Client.Stats()` |
| Shared loads, merged | Core flights and callers joining existing flights |
| Source callbacks, records | Independently counted physical backend entries and requested records |
| Table ops/s | All completed caller operations divided by measured phase time |
| Processing speed | Current scenario only; completed-operation deltas sampled every 200 ms. The value is the latest interval rate. Histories reset when scenarios change; a waiting label means no interval has been measured yet. |
| p50/p95/p99 | Approximate upper bounds of power-of-two microsecond buckets; all outcomes |
| Success p99 | Successful-operation latency only, excluding fast rejection |
| Entries, LRU, age, idle GC | Actual retained-entry and removal statistics |
| Active, queued, rejected | Execution occupancy and admission outcomes |
| Retained | Failed reads with previous data still available |
| Updates | Notifications consumed by three native subscribers to key zero |
| Heap, Go GC, goroutines | Whole-process resources, including the source dataset |

Set, Update, GetState, and subscriber notifications are not counted as cache hits.
Bulk callbacks may return many records. Deliberate source failures and overload
rejections remain separate from corruption. Each successful data-returning call
checks its ID, length, and first/last payload bytes; it does not hash every byte.

## Ownership and message-loop integration

Workers perform queries in the background. Only Bubble Tea `Update` mutates
display state. Five telemetry messages per second copy bounded counters and
charts; individual requests never enqueue UI messages. Histogram memory is fixed,
and each rolling chart retains at most sixty samples.

Every scenario owns its Client, optional Batcher, and three disabled native
QueryHandles for key zero. Notification readers drain until their handles close;
slow readers can skip states. The observed key remains exempt from idle GC.
After admissions stop, calls drain, subscribers close, final statistics are
captured, and Client.Close releases cache state. Dataset payloads remain immutable
and shared across scenarios; local writes replace record values.

## Errors and limitations

Invalid dimensions are rejected before dataset preparation. Report write errors
are returned. Cancellation produces a partial report with `Complete: false`.
Injected failure and rejection are expected scenario outcomes. Invalid returned
records stop the suite with an error.

This is a closed-loop synthetic integration workload, including terminal and
telemetry overhead. It is not a cache microbenchmark or a production latency
claim. Cold scan and LRU churn deliberately repeat the same full-keyspace
distribution. Without a real external service, source latency and failure are
simulated, while cache, retry, batching, and budget behavior run in soroi.

## Verification

From `examples/bubbletea`:

```sh
go vet ./...
go test -race ./... -count=1
go build -o /tmp/soroi-bubbletea .
```

Tests cover bounded configuration, data validation, finite real-query scenarios,
controlled shared loading, report output, terminal dimensions, cancellation,
and the actual Bubble Tea event loop.
