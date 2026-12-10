# soroi performance console

A Bubble Tea v2 terminal for running soroi performance workloads. The main view
shows dataset size, concurrent callers, completed operations, throughput, memory
allocation, and workload-specific cache evidence. A result table compares all four
workloads and their actual load counts after completion.

## Run

The standalone example requires Go 1.26 or later. Its local replacement keeps
UI dependencies separate from the Go 1.22 library.

```sh
cd examples/bubbletea
go run .
```

Press `a` to run four workloads over 1,000,000 materialized records with 256-byte
payloads, using 64 concurrent callers for six seconds per workload. Payloads
occupy 244.1 MiB before record headers, cache entries, and runtime overhead.
Preparation and preloading happen before measurement.

The main view groups performance and workload counters in a bordered
three-column table. Shorter windows reduce blank spacing and retain the same
table and counters.

Use 116 columns by 24 rows for the main view with its Go gopher. The results
page needs 76 columns by 24 rows. Narrower terminals show compact measurements.

The mascot is drawn directly from a hand-authored character grid in `gopher.go`.
Its flat colors and half-block characters occupy 36 columns by 18 rows. No image
file or terminal image protocol is used. It is hidden when color is unavailable.
The character drawing is prepared before workload measurements start.

| Key | Action |
| --- | --- |
| `a` | Run all four workloads |
| `j` / down, `k` / up | Select a workload |
| enter / space / `r` | Start the selected workload, or stop and drain active work |
| `d` | Toggle between the current workload and the result table |
| `l` | Switch Simplified Chinese and English |
| `q` / ctrl+c | Cancel and exit after admitted work drains |

## Workloads

| Display | JSON identifier | Operation and working set |
| --- | --- | --- |
| Cache reads | `Warm cache` | Preload up to 4,096 records, then repeatedly Fetch fresh values |
| Shared-key reads | `Load sharing` | Concurrently Fetch one key with zero freshness and a simulated source delay |
| Batch reads | `Batch loading` | Traverse the keyspace; collect requests for 1 ms, up to 128 keys per callback |
| Mixed reads/writes | `Mixed writes` | Up to 4,096 keys; 85% Fetch, 5% Set, 5% Update, 5% invalidation |

Each workload owns a fresh Client. Generated source records are shared and
immutable. Fault injection, expiration demonstrations, overload demonstrations,
and additional subscribers are excluded from measured traffic.

## Measurement contracts

- **Dataset:** configured record count multiplied by payload bytes. This is
  source payload capacity, not the number of records visited or bytes copied.
- **Working set:** source keys that the current workload can address. It is
  shown beside the source delay and applicable cache capacity.
- **Completed operations:** actual finished calls, including errors, writes, and
  invalidations. Repeated reads count again; this is not a unique-record count.
- **Throughput:** the current 200 ms interval while running. Completed workloads
  and result-table rows show completed operations divided by actual elapsed time.
  Different workloads are not combined into one throughput score.
- **Allocations:** process `TotalAlloc` and `Mallocs` deltas since this workload's
  preparation finished. `B/op` and `allocs/op` divide these deltas by completed
  operations. Source generation and preloading are excluded; UI and telemetry
  allocations during the run are included. These are integration measurements,
  not library-only allocation counts. Small positive values display a lower-than
  threshold instead of rounding to zero.
- **Cache evidence:** cache reads show hits and hit rate; shared-key reads show requests and merged
  requests; batch reads show records and mean batch size; mixed traffic shows
  hits and writes. Every workload shows its own actual source callback count.
  The result table preserves each workload's evidence and loads separately.

The shared-key and batch workloads default to **2 ms simulated source latency**.
A nonzero applied delay has a bold red heading; zero delay is omitted.
The result table identifies delayed workloads as well.
Their throughput includes that wait and cannot be compared directly with pure
cache reads as a measure of cache overhead. Use `-backend-delay=0` when measuring
without simulated I/O. Batch collection still has its 1 ms window.

Chart samples reset when the workload changes. The final table appears
automatically after the suite; `d` returns to the selected workload. Chinese display magnitudes use 万 and 亿; reports
preserve original numeric counters. The terminal uses embedded go-intl v0.2.0
JSON catalogs in `locales/en.json` and `locales/zh-CN.json`.

## Configuration

| Flag | Default | Meaning |
| --- | --- | --- |
| `-records` | `1000000` | Materialized source records |
| `-payload` | `256` | Immutable payload bytes per record |
| `-workers` | `64` | Concurrent caller loops, from 1 through 4096 |
| `-capacity` | `16384` | Cache limit for batch reads |
| `-phase-duration` | `6s` | Admission duration for each workload, followed by draining |
| `-backend-delay` | `2ms` | Simulated source delay for shared-key and batch reads; 0..1s |
| `-requests` | `0` | Positive values set an exact operation count per workload instead of duration |
| `-auto` | `false` | Start the suite automatically; exit two seconds after results |
| `-headless` | `false` | Run the same suite without terminal rendering; print JSON |
| `-report` | empty | Write measurements to an existing parent directory |

Source payloads plus a conservative record-header allowance must fit within
1 GiB. Cache/runtime allocations are additional. Returned records are checked
for identity, payload length, and first/last bytes; reads do not copy or hash
all payload bytes. This is a closed-loop synthetic integration workload with
instrumentation overhead, not the library's cache microbenchmark matrix.

## Record results

```sh
go run . -auto -records 1000000 -payload 256 -workers 128 \
  -phase-duration 6s -report /tmp/soroi-performance.json
```

Finite verification:

```sh
go run . -headless -records 128 -payload 32 -workers 4 -capacity 8 \
  -requests 128 -report /tmp/soroi-smoke.json
```

The report contains four workloads, each with 128 completed operations, and
`Complete: true`. Tests cover actual queries, accounting, cancellation, terminal
messages, language switching, result tables, and chart resets.

See the [English guide](../../docs/bubbletea.en-US.md) and
[Chinese guide](../../docs/bubbletea.zh-CN.md).
