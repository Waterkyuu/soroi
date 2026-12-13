# Application workload benchmarks

[简体中文](business-benchmarks.zh-CN.md)

Compare source calls and request latency when many callers read an expired key, Redis becomes unavailable, a deadline expires or reads are batched.

## Run the scenarios

Install Go 1.26 or later and put `redis-server` on your `PATH`. Run the following command from the repository root.

```sh
go -C benchmarks/scenarios run .
```

The command writes eight JSON lines to standard output, one `baseline` and one `soroi` record per scenario. The [Redis fixture](../benchmarks/scenarios/redis.go) starts and stops its own server to simulate an outage.

## Workload configuration and baselines

The [scenarios](../benchmarks/scenarios/scenarios.go) use 32 workers issuing 1,000 requests in total. Each worker waits for its previous request before issuing the next. The simulated source takes 2 ms for one key or a whole batch.

| Scenario | Baseline | soroi variant |
| --- | --- | --- |
| `hot-expiry` | Every caller executes the source directly | Preinstall one key, advance an injected freshness clock to expiration once, then Fetch the same key with a one-minute freshness policy |
| `redis-outage` | Unbounded soroi loads of distinct keys with Redis fallback | The same path with one Executor, MaxConcurrent 8 and MaxQueued 0 |
| `downstream-timeout` | Distinct-key soroi loads, each with a 1 ms caller deadline | The same deadlines plus an Executor with MaxConcurrent 8 and MaxQueued 0 |
| `batching` | Each distinct key executes an individual callback | Batcher.Load collects concurrent distinct keys into bulk callbacks, with a 1 ms window and at most 64 keys |

## Metric definitions and measurement scope

`all_p99_ms` includes rejected and timed-out requests. `success_p99_ms` only includes successful responses. Both use nearest rank and start timing when a worker issues its call. `source_calls` counts callback entries, including failed attempts. `peak_source_calls` measures simultaneous executions.

Compare `success_rate`, `rejected` and `timeouts` alongside latency. Fast rejections can lower overall P99. When no requests succeed, `success_p99_ms` is `null`.

The allocation delta includes worker execution and cleanup in the entire process. With a fixed number of callers, slower responses reduce arrival rate. Use your own key distribution, arrival pattern and failure modes to estimate production capacity.

[Protect the source](shared-cache.en-US.md#protect-the-source-during-cache-failures) · [Execution limits](execution.en-US.md) · [Batching](batching.en-US.md)
