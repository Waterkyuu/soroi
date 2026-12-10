# soroi query stress console

A Bubble Tea v2 terminal dashboard for real soroi traffic over a materialized
dataset. It displays fresh-cache hits, shared loads, physical source callbacks,
approximate latency quantiles, execution queues, eviction, expiration, retries,
retained data, subscriptions, and process memory. No external service is needed.

Requires Go 1.26 or later. This independent module keeps TUI dependencies out of
the Go 1.22 core. Its `replace` directive uses the repository checkout.

## Run

From the repository root:

```sh
cd examples/bubbletea
go run .
```

The default view explains one selected or running scenario in two muted
sentences describing the operation and data behavior, highlights its two
relevant outcomes, and shows one throughput chart. Press `d` to switch to the
complete scenario table and secondary statistics; press `d` again to return.
Use at least 116 columns by 24 rows for the guided view with its blue Go gopher,
or 76 columns by 33 rows for details. Smaller terminals show compact guidance. The default
dataset contains 1,000,000 actual records with 256 payload bytes each. Payloads
alone occupy about 244 MiB, plus record headers and runtime/cache overhead.
Dataset preparation happens off the UI loop and is excluded from phase timing.

Charts show only the current scenario. Automatic phase transitions and idle
scenario selection clear their histories. Processing speed shows a localized
waiting label until
a complete sampling interval exists, then shows the latest interval rate.
Completed charts retain their final samples; the separate progress bar shows
run completion. Chinese overview counts use 万 and 亿, with rates such as
`每秒 480万次`; English rates use `operations/s`. Display counts are rounded,
while JSON reports retain the original numeric counters.

| Key | Action |
| --- | --- |
| `a` | Run all nine scenarios |
| `j` / down, `k` / up | Select a scenario |
| `d` | Switch between the guided overview and detailed measurements |
| `l` | Switch between Simplified Chinese (default) and English |
| enter / space / `r` | Run the selected scenario, or stop and drain active work |
| `q` / ctrl+c | Cancel active work, drain the run, and quit |

Run and save a complete workload automatically:

```sh
go run . -auto -records 1000000 -payload 256 -workers 128 \
  -capacity 16384 -phase-duration 8s -report /tmp/soroi-stress.json
```

The final screen remains visible for two seconds before exit. JSON contains all
phase results and runtime/configuration details; deliberate failure and overload
outcomes are reported separately from successful operations.

Display copy uses go-intl v0.2.0 with embedded JSON catalogs in
`locales/en.json` and `locales/zh-CN.json`. Related messages are grouped under
`app`, `status`, `overview`, `metric`, `keys`, `compact`, `detail`, `table`, and
`phase`; each scenario groups its `title`, `activity`, and `watch` text.
Language switches update the current
view without restarting the workload; JSON report labels remain stable in English.

## Scenarios

| Scenario | Actual workload |
| --- | --- |
| Cold scan | Start empty, traverse the full source keyspace, retain at most `capacity` entries |
| Warm cache | Preload up to 4,096 records before timing, then Fetch fresh data |
| Load sharing | Revalidate one stale key with concurrent callers and a delayed source |
| LRU churn | Repeatedly scan the source keyspace through a strictly bounded cache |
| Age + idle GC | Move between 256-key windows every 200 ms; MaxAge is 100 ms and GCTime is 150 ms |
| Failure recovery | Preload up to 64 records, fail identities divisible by eleven, retry once, then recover after two thirds of the phase |
| Overload guard | Limit callbacks and queue length to `max(1, workers/8)` each; count queue rejection explicitly |
| Batch loading | Collect distinct keys for 1 ms, up to 128 per callback; apply the budget to bulk callbacks |
| Mixed writes | Approximately 85% Fetch, 5% Set, 5% Update, and 5% invalidation |

Scenarios use separate Clients and counters. The generated backend dataset is
reused. Three disabled native subscribers observe key zero in each phase;
Updates counts notifications actually consumed and may skip intermediate states.
The observed key does not participate in idle collection while subscribed.

## Configuration

| Flag | Default | Contract |
| --- | --- | --- |
| `-records` | `1000000` | Materialized source identities, not guaranteed resident cache entries |
| `-payload` | `256` | Immutable payload bytes per record |
| `-workers` | `64` | Closed-loop callers; allowed range 1..4096 |
| `-capacity` | `16384` | Entry limit for cold scan, LRU churn, overload, and batch scenarios |
| `-phase-duration` | `6s` | Time to stop admission; admitted calls are drained afterward |
| `-backend-delay` | `2ms` | Simulated source delay for sharing, failure, overload, and batching; 0..1s |
| `-requests` | `0` | Positive values replace the duration with a fixed operation count per phase |
| `-auto` | `false` | Start the full suite and exit after its final screen |
| `-headless` | `false` | Run the same suite without terminal rendering and print JSON |
| `-report` | empty | Write JSON to this file; its parent directory must already exist |

Preparation rejects datasets whose payload plus a conservative record-header
allowance exceeds 1 GiB. Cache and runtime allocations are additional. Fixed
request-count runs keep injected failures enabled throughout the recovery phase
so tests do not depend on elapsed time. All successful data-returning calls check
the record identity, payload length, and first/last bytes.

## Metric interpretation

- Hit ratio is `CacheHits / (CacheHits + CacheMisses)` from `Client.Stats()`.
  Set, Update, inspection reads, and subscriber notifications are not cache hits.
- Scenario ops/s includes success, error, and rejection. The rolling throughput
  chart samples completed operations every 200 ms; table rows show phase averages.
- Shared loads are `Stats.Loads`; source callbacks are counted independently at
  the backend. A bulk callback can return many source records.
- p50/p95/p99 are upper bounds of power-of-two microsecond histogram buckets.
  They include all outcomes. Successful-operation p99 is reported separately so
  fast rejection is not presented as improved successful-request latency.
- Heap, Go GC count, and goroutine count describe this entire process. Heap
  includes the source dataset and does not measure cache memory alone.
- Error outcomes deliberately injected by a scenario are not data corruption.
  Retained counts failed reads for which previous data remains available.

This is a closed-loop synthetic integration workload with UI/telemetry overhead,
not the cache microbenchmark matrix, a production SLA, or an external load test
of terminal input. It renders bounded telemetry instead of one row per request.
Cold scan and LRU churn intentionally use the same distribution as repeatable
capacity-pressure passes; they are not independent algorithms.

## Verify

```sh
go vet ./...
go test -race ./... -count=1
go build -o /tmp/soroi-bubbletea .
go run . -headless -records 128 -payload 32 -workers 4 -capacity 8 \
  -requests 128 -report /tmp/soroi-smoke.json
```

The finite run produces nine phases, each with 128 completed operations, and
`Complete: true`. Timing-dependent expiration or overload is not guaranteed in
this small run. Tests also exercise actual Bubble Tea messages, resize handling,
bounded histograms, cold/warm accounting, shared loading, and cancellation.

See the [English guide](../../docs/bubbletea.en-US.md) and
[Chinese guide](../../docs/bubbletea.zh-CN.md) for integration and ownership.
