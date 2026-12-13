# Application workload benchmarks

[简体中文](business-benchmarks.zh-CN.md)

One thousand requests for the same expired key all succeeded. Sharing cut source calls from 1,000 to one. Yet P99 rose from 2.377 ms to 2.668 ms. The last callers waiting for that one read still paid its full latency.

## Workload configuration and baselines

The [scenarios](../benchmarks/scenarios/scenarios.go) use 32 workers issuing 1,000 requests in total. Each worker waits for its previous request before issuing the next. The simulated source takes 2 ms for one key or a whole batch.

| Scenario | Baseline | soroi variant |
| --- | --- | --- |
| `hot-expiry` | Every caller executes the source directly | Preinstall one key, advance an injected freshness clock to expiration once, then Fetch the same key with a one-minute freshness policy |
| `redis-outage` | Unbounded soroi loads of distinct keys with Redis fallback | The same path with one Executor, MaxConcurrent 8 and MaxQueued 0 |
| `downstream-timeout` | Distinct-key soroi loads, each with a 1 ms caller deadline | The same deadlines plus an Executor with MaxConcurrent 8 and MaxQueued 0 |
| `batching` | Each distinct key executes an individual callback | Batcher.Load collects concurrent distinct keys into bulk callbacks, with a 1 ms window and at most 64 keys |

## Source calls, latency, and success rates

The [raw records](../benchmarks/business-darwin-arm64.jsonl) contain three repetitions of each pair, recorded on October 27, 2026 on an Apple M3 Pro, Darwin arm64, Go 1.27.1, `GOMAXPROCS=4` and Redis 8.10.0. Each cell is the median of that field across repetitions.

| Scenario | Variant | Source calls | Peak source calls | Success % | Rejected | Timeouts | All P95 ms | All P99 ms | Success P99 ms | Allocated KiB |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| hot-expiry | baseline | 1000 | 32 | 100.0 | 0 | 0 | 2.339 | 2.377 | 2.377 | 276.1 |
| hot-expiry | soroi | 1 | 1 | 100.0 | 0 | 0 | 0.197 | 2.668 | 2.668 | 56.9 |
| redis-outage | baseline | 1000 | 32 | 100.0 | 0 | 0 | 2.617 | 3.125 | 3.125 | 4085.0 |
| redis-outage | soroi | 123 | 8 | 12.3 | 877 | 0 | 2.371 | 2.506 | 2.637 | 1636.2 |
| downstream-timeout | baseline | 1000 | 32 | 0.0 | 0 | 1000 | 1.272 | 1.305 | n/a | 2009.3 |
| downstream-timeout | soroi | 119 | 8 | 0.0 | 871 | 129 | 1.038 | 1.177 | n/a | 1677.2 |
| batching | baseline | 1000 | 32 | 100.0 | 0 | 0 | 2.361 | 2.405 | 2.405 | 247.6 |
| batching | soroi | 32 | 1 | 100.0 | 0 | 0 | 3.643 | 4.085 | 4.085 | 540.5 |

**Redis outage.** The [fixture](../benchmarks/scenarios/redis.go) stops its private Redis process before the reads. With eight slots and no queue, peak source concurrency fell from 32 to eight. That protected the source at the cost of 877 rejected reads. A lower P99 alone hides the loss of availability.

**Deadline.** A 1 ms caller deadline expires before the 2 ms source can respond. Both variants had zero successes. Successful P99 is undefined. Some callers can time out before the loader starts.

**Batching.** 32 callbacks served all 1,000 reads. The 1 ms collection window raised successful P99 to 4.085 ms. Measure your backend at several batch sizes before choosing a window.

## Metric definitions and measurement scope

`all_p99_ms` includes rejected and timed-out requests. `success_p99_ms` only includes successful responses. Both use nearest rank and start timing when a worker issues its call. `source_calls` counts callback entries, including failed attempts. `peak_source_calls` measures simultaneous executions.

The allocation delta includes worker execution and cleanup in the entire process. With a fixed number of callers, slower responses reduce arrival rate. Use your own key distribution, arrival pattern and failure modes to estimate production capacity.

[Protect the source](shared-cache.en-US.md#protect-the-source-during-cache-failures) · [Execution limits](execution.en-US.md) · [Batching](batching.en-US.md)
