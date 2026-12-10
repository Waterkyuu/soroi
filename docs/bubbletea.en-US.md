# Performance testing with Bubble Tea

[简体中文](bubbletea.zh-CN.md)

The [performance console](../examples/bubbletea/) uses Bubble Tea to run soroi query workloads
against a local dataset and displays operation volume, throughput, allocation
cost, and workload-specific cache evidence. It runs four distinct workloads and
shows a comparison table when done.

## Running the console

The example is an independent Go 1.26 module using the repository checkout
through `replace`. The core library continues to support Go 1.22. No external
service or credentials are required.

```sh
git clone https://github.com/Waterkyuu/soroi.git
cd soroi/examples/bubbletea
go run .
```

Press `a` to generate 1,000,000 records with 256-byte payloads, then run each
workload for six seconds with 64 concurrent callers. Dataset generation and
preloading are outside measured time. The configured source payload is
244.1 MiB; cache entries, record headers, and runtime memory are additional.

The dataset dimensions appear at the top. Completed operations appear separately
from source size: repeatedly querying one record can finish many operations
without visiting the entire dataset. Each workload also displays its working
set, simulated source delay, and applicable cache capacity.

A bordered three-column table separates throughput and allocation measurements
from the current workload’s counters. Shorter windows reduce blank spacing and
retain the same table and measurements.

The main view needs 116 columns by 24 rows to include the Go gopher. The result
table needs 76 columns by 24 rows. Smaller windows show compact measurements.

The mascot is drawn directly from a hand-authored character grid in `gopher.go`.
Its flat colors and half-block characters occupy 36 columns by 18 rows. No image
file or terminal image protocol is used. It is hidden when color is unavailable.
The character drawing is prepared before workload measurements start.

## Usage

### Run or select workloads

Use `j`/`k` or arrow keys to select a workload, then enter, space, or `r` to run
it. Press those keys again to stop admission and drain active operations. `q` or
ctrl+c cancels and exits after work drains. Press `d` for the comparison table.
The table appears automatically after a complete suite; `d` returns to the selected workload.

| Workload | Measured operation |
| --- | --- |
| Cache reads | Repeated fresh Fetch calls over up to 4,096 preloaded keys |
| Shared-key reads | Concurrent readers of one key, with zero freshness |
| Batch reads | Distinct-key reads collected for 1 ms, up to 128 keys per bulk callback |
| Mixed reads/writes | 85% Fetch, 5% Set, 5% Update, and 5% invalidation over up to 4,096 keys |

Each workload uses a separate Client. The console does not inject source
failures or add subscribers to measured traffic. Shared-key and batch reads use
**2 ms simulated source latency** by default. A nonzero applied delay has a bold red heading, and zero delay is omitted.
The result table identifies delayed workloads as well. Their throughput includes this
wait; it is not directly comparable to fresh-cache throughput as cache overhead.
Use `-backend-delay=0` to disable simulated source latency. Batch collection
retains its 1 ms window.

### Switch languages

Press `l` to switch between Simplified Chinese and English. Workload state,
measurements, and chart history remain intact. Display copy uses go-intl v0.2.0
and embedded nested JSON catalogs in `examples/bubbletea/locales/en.json` and
`zh-CN.json`. `intl.LoadFS` loads them and `intl.New` compiles them once per
console, with English fallback. Both catalogs must have matching keys.

Chinese magnitude labels use 万 and 亿. JSON report identifiers remain English
and counters retain their original numeric values.

### Save a performance run

```sh
go run . -auto -records 1000000 -payload 256 -workers 128 \
  -capacity 16384 -phase-duration 6s -report /tmp/soroi-performance.json
```

`-auto` starts all four workloads and exits two seconds after the final table.
`-report` writes configuration and measurements; its parent directory must
exist. Measured duration includes draining admitted operations.

### Verify a fixed operation count

```sh
go run . -headless -records 128 -payload 32 -workers 4 -capacity 8 \
  -requests 128 -report /tmp/soroi-smoke.json
python3 -c 'import json; r=json.load(open("/tmp/soroi-smoke.json")); print(r["Complete"], len(r["Phases"]), [p["Completed"] for p in r["Phases"]])'
```

Expected final output:

```text
True 4 [128, 128, 128, 128]
```

The first command also prints the JSON report. A positive `-requests` replaces
the duration limit with an exact number of admitted operations per workload.

## Configuration

The [example README](../examples/bubbletea/) lists every flag. Defaults are
1,000,000 records, 256 payload bytes, 64 callers, six seconds per workload,
16,384 bounded-cache entries, and 2 ms simulated source delay. Callers must be
1..4096 and source delay 0..1s. Payload plus a conservative record-header
allowance is limited to 1 GiB; cache and runtime allocations are additional.

## Measurement contracts

| Display or report field | Meaning |
| --- | --- |
| Dataset | Configured source record count and payload bytes, not actual bytes copied |
| Working set | Source identities the current workload can address |
| Completed operations | Finished calls, including writes, invalidation, and errors; repeated access counts again |
| Live operations/second | Completed-operation deltas sampled every 200 ms |
| Result-table mean | Workload completed operations divided by its actual elapsed time |
| B/op | Process allocated bytes since workload preparation divided by completed operations |
| allocs/op | Process allocation count since workload preparation divided by completed operations |
| Errors | Failed operations, rejected work, or invalid returned data; shown with performance |
| Allocated bytes | This workload’s `TotalAlloc` delta, excluding dataset preparation and preloading |
| Cache evidence | Hits/rate for cached reads, requests/merging for shared reads, records/batch size for batching, hits/writes for mixed traffic |
| Actual loads | Physical backend callback entries; a bulk callback can return several records |

Chart histories reset at workload changes. An unmeasured interval is displayed
as waiting. Completed means remain available in the table; unlike the chart,
they use the entire measured workload. Different workloads are not combined
into one throughput score.

## Behavior and limitations

Clients and optional batching resources are drained and closed after each
workload. The dataset is shared and immutable. Successful data returns are
validated for identity, payload length, and boundary bytes. Reads do not copy or
scan the full payload, so record size is not a memory-bandwidth measurement.

Allocation baselines reset for each workload after preparation and preloading.
The counters measure the whole Go process, including terminal rendering and
telemetry during the run. They are allocation deltas rather than live heap size,
and do not isolate allocations made by soroi alone. Small positive averages are
shown as a lower-than threshold rather than rounded to zero. Cache evidence and
actual load counts are also scoped to each workload and preserved in the table.
The console is a closed-loop integration test separate from the library's cache
microbenchmark matrix.

## Complete examples and related guides

- [Performance console source and flags](../examples/bubbletea/)
- [Observability](observability.en-US.md)
- [Cache configuration](cache.en-US.md)
