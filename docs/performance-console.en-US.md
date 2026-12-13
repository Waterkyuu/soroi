# Read the numbers behind a million records

[简体中文](performance-console.zh-CN.md)

The first workload in the [performance console](../benchmarks/console/) can complete millions of reads without calling the loader once. Start with two numbers in the results table. How many calls finished, and how many reached the source?

![Throughput and source calls across four workloads](../assets/soroi-benchmark-console.gif)

## Follow a single Fetch

The dataset contains 1,000,000 records with 256 bytes of payload each. The first workload warms up to 4,096 keys before measurement. When `Fetch` finds a fresh value, completed operations and hits each increase by one. Actual loads stay flat.

## Change the workload and the question

| Workload | Measured operation |
| --- | --- |
| Cache reads | Repeated fresh Fetch calls over up to 4,096 preloaded keys |
| Shared-key reads | Concurrent readers of one key, with zero freshness |
| Batch reads | Direct `Batcher.Load` calls submit each key twice, with a 1 ms collection window and up to 128 keys per bulk callback |
| Mixed reads/writes | 90% Fetch and 10% Set over the same set of up to 4,096 preloaded keys |

**Shared reads.** If 64 calls all join a single cold load, expect one loader entry and 63 joins. With zero freshness, the next caller after completion starts another load. Check the merge count before comparing throughput.

**Batching.** Suppose 128 successful reads deliver 64 keys to the backend in two callbacks. That gives 64 shared reads and a mean batch size of 32. The callback count alone cannot tell you how many keys were deduplicated.

**Mixed traffic.** A `Set` counts as a completed operation and a write. Only reads can produce cache hits. Use the read count as the denominator for hit rate.

## Compare like with like

Each workload has its own client or batcher. The defaults use 64 callers for six seconds per workload. Shared and batched reads include a simulated 2 ms backend delay. Batching also includes the 1 ms collection window. The two cache workloads have no simulated delay.

| Display or report field | Meaning |
| --- | --- |
| Dataset | Configured source record count and payload bytes, not actual bytes copied |
| Working set | Source identities the current workload can address |
| Completed operations | Finished calls, including writes and errors; repeated access counts again |
| Live operations/second | Completed-operation deltas sampled every 200 ms |
| Result-table mean | Workload completed operations divided by its actual elapsed time |
| B/op | Process allocated bytes since workload preparation divided by completed operations |
| allocs/op | Process allocation count since workload preparation divided by completed operations |
| Errors | Failed operations, rejected work, or invalid returned data; shown with performance |
| Allocated bytes | This workload’s `TotalAlloc` delta, excluding dataset preparation and preloading |
| Workload evidence | Hits/rate for cached reads, requests/merging for shared reads, read requests/backend keys for batching, hits/writes for mixed traffic |
| Actual loads | Physical backend callback entries; a bulk callback can return several records |

The chart samples every 200 ms. The table divides all completions by actual elapsed time, including the time to finish admitted work. Check errors before treating a higher rate as an improvement.

`B/op` and `allocs/op` use process-wide allocation deltas after warmup, including the UI. The checks inspect record identity, length and boundary bytes. A hit need not copy all 256 bytes, so multiplying throughput by payload size would overstate memory bandwidth.

[Measure your own client](observability.en-US.md) · [Tune the batch window](batching.en-US.md) · [Bound concurrent loads](execution.en-US.md)
