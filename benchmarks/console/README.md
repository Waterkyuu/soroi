# soroi performance console

A visual stress-testing tool for soroi performance workloads. The main view
shows dataset size, concurrent callers, completed operations, throughput, memory
allocation, and workload-specific cache evidence. A result table compares all four
workloads and their actual load counts after completion.

## Run

The standalone tool requires Go 1.26 or later. Its local replacement keeps
UI dependencies separate from the Go 1.22 library.

```sh
cd benchmarks/console
go run .
```

Press `a` to run four workloads over 1,000,000 materialized records with 256-byte
payloads, using 64 concurrent callers for six seconds per workload. Payloads
occupy 244.1 MiB before record headers, cache entries, and runtime overhead.
Preparation and preloading happen before measurement.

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
| Batch reads | `Batch loading` | Call `Batcher.Load` directly, submitting each key twice with a 1 ms collection window and up to 128 keys per callback |
| Mixed reads/writes | `Mixed writes` | 90% Fetch and 10% Set over the same set of up to 4,096 preloaded keys |

Each cache workload owns a fresh Client. Batch reads use a standalone Batcher.
Generated source records are shared and immutable. Fault injection, expiration
demonstrations, overload demonstrations, and additional subscribers are excluded
from measured traffic.

## Measurement contracts

- **Dataset:** configured record count multiplied by payload bytes. This is
  source payload capacity, not the number of records visited or bytes copied.
- **Working set:** source keys that the current workload can address. The
  console also shows the simulated source delay when active.
- **Completed operations:** actual finished calls, including writes and errors.
  Repeated reads count again; this is not a unique-record count.
- **Throughput:** the current 200 ms interval while running. Completed workloads
  and result-table rows show completed operations divided by actual elapsed time.
  Different workloads are not combined into one throughput score.
- **Allocations:** process `TotalAlloc` and `Mallocs` deltas since this workload's
  preparation finished. `B/op` and `allocs/op` divide these deltas by completed
  operations. Source generation and preloading are excluded; UI and telemetry
  allocations during the run are included. These are integration measurements,
  not library-only allocation counts. Small positive values display a lower-than
  threshold instead of rounding to zero.
- **Workload evidence:** cache reads show hits and hit rate; shared-key reads show
  requests and merged requests; batch reads show read requests and backend key
  entries; mixed traffic shows hits and writes. Every workload shows its
  own source callback count. The batch result row retains all three counts.
  Overlapping requests for a key share a load. Repeated keys can appear in a
  later backend callback after the earlier load has completed.

The shared-key and batch workloads default to **2 ms simulated source latency**.
A nonzero applied delay has a bold red heading; zero delay is omitted.
The result table identifies delayed workloads as well.
Their throughput includes that wait and cannot be compared directly with pure
cache reads as a measure of cache overhead. Use `-backend-delay=0` when measuring
without simulated I/O. Batch collection still has its 1 ms window.

Chart samples reset when the workload changes. The final table appears
automatically after the suite; `d` returns to the selected workload. Chinese display magnitudes use 万 and 亿; reports
preserve original numeric counters.

## Configuration

| Flag | Default | Meaning |
| --- | --- | --- |
| `-records` | `1000000` | Materialized source records |
| `-payload` | `256` | Immutable payload bytes per record |
| `-workers` | `64` | Concurrent caller loops, from 1 through 4096 |
| `-capacity` | `16384` | Legacy value retained in the JSON report for compatibility |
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
go run . -headless -records 128 -payload 32 -workers 4 \
  -requests 128 -report /tmp/soroi-smoke.json
```

The report contains four workloads, each with 128 completed operations, and
`Complete: true`. Tests cover actual queries, accounting, cancellation, terminal
messages, language switching, result tables, and chart resets.

See the [English guide](../../docs/performance-console.en-US.md) and
[Chinese guide](../../docs/performance-console.zh-CN.md).
