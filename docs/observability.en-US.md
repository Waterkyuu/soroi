# Client statistics and observability

[简体中文](observability.zh-CN.md)

A page opens twice and displays the same greeting. A request log shows two reads. Use the client counters to find out how much work the second one caused.

## Repeated queries and cache reuse

Both reads use one client and one key to isolate the effect of a cache hit on load counts.

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
load := func(context.Context) (string, error) {
	return "hello", nil
}
for i := 0; i < 2; i++ {
	if _, err := soroi.Fetch(
		context.Background(),
		client,
		"greeting",
		load,
	); err != nil {
		panic(err)
	}
}
```

The minute of freshness keeps the second read on the local path. Both callers still get a result.

## Cache hit and load statistics

The snapshot from `client.Stats()` shows hits, misses, loads and retained entries. Together these counters distinguish reads from loads.

```go
state := client.Stats()
fmt.Printf(
	"hits=%d misses=%d loads=%d entries=%d\n",
	state.CacheHits,
	state.CacheMisses,
	state.Loads,
	state.CacheEntries,
)
```

```text
hits=1 misses=1 loads=1 entries=1
```

The miss started a load. Its result created one entry. The hit reused that entry. If the second caller had arrived during the first load, the counters would instead show two misses, one `MergedRequests` and one `Loads`.

<details>
<summary>Complete example · main.go</summary>

```go
package main

import (
	"context"
	"fmt"
	"time"

	soroi "github.com/Waterkyuu/soroi"
)

// main demonstrates one load followed by a fresh cache hit.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	load := func(context.Context) (string, error) {
		return "hello", nil
	}
	for i := 0; i < 2; i++ {
		if _, err := soroi.Fetch(
			context.Background(),
			client,
			"greeting",
			load,
		); err != nil {
			panic(err)
		}
	}
	state := client.Stats()
	fmt.Printf(
		"hits=%d misses=%d loads=%d entries=%d\n",
		state.CacheHits,
		state.CacheMisses,
		state.Loads,
		state.CacheEntries,
	)
}
```

</details>

## Interval statistics and hit rates

Take a snapshot at the start and end of the operation. With the same client and loader, the following extra read should add one hit if the minute has not elapsed. Avoid dividing by zero in an idle window.

```go
before := client.Stats()
if _, err := soroi.Fetch(context.Background(), client, "greeting", load); err != nil {
	panic(err)
}
after := client.Stats()
hits := after.CacheHits - before.CacheHits
misses := after.CacheMisses - before.CacheMisses
if total := hits + misses; total > 0 {
	fmt.Printf("%.1f%%\n", 100*float64(hits)/float64(total))
}
```

These counters cover all callers sharing the client. `CacheEntries` is a current size, so read its absolute value. To measure actual SQL or HTTP requests, instrument the callback that performs the I/O. A batch may serve many keys with one backend call.

## Metric interpretation and troubleshooting

| Symptom | First check |
| --- | --- |
| Low hit rate, few source reads | `MergedRequests` and the size of each batch |
| `Loads` stays flat but traffic rises | `Retries` and the callback’s own request count |
| A single key keeps reloading | [Filter diagnostic events by key](events.en-US.md) |

## Statistics fields

| Field | Meaning |
| --- | --- |
| `CacheHits` | Valid non-forced `Fetch`, `FetchWithExpiry`, and `Prefetch` calls, enabled `Query` construction, or disabled-to-enabled transitions reusing fresh data |
| `CacheMisses` | Those decisions without fresh data, counted once per call or transition, including `ErrNoFetcher` |
| `MergedRequests` | Calls or enabled consumers joining existing work, counted once even if owner cancellation requires a replacement load |
| `Loads` | Shared operations started, including explicit `Refetch` and automatic invalidation refreshes; retries belong to the same operation |
| `LoadSuccesses` | Completed operations with no final error |
| `LoadFailures` | Completed operations with a final error other than cancellation or deadline expiration |
| `LoadCancellations` | Operations ending with cancellation or a deadline error; canceling only a waiting consumer does not cancel shared work |
| `Retries` | Actual additional loader attempts; canceled backoff waits do not count |
| `TotalLoadDuration` | Sum of elapsed time for completed operations, including scheduling, retry waits, and cancellation; measured independently of `Options.Clock` |
| `CacheEntries` | Current retained results and errors, excluding empty type metadata; over-age data awaiting a cache operation is still counted |
| `LRUEvictions` | Results or errors discarded to enforce `MaxEntries` |
| `GCCollections` | Keys removed by inactive-cache timers |
| `AgeExpirations` | Values cleared when cache operations discover they have reached `MaxAge`, once per installed value |

## Measurement scope and counting rules

`Get`, `GetState`, handle `Snapshot()`, disabled query construction, and invalid or already-canceled calls do not count as cache decisions. A fresh fallback containing an error is still a cache hit. Creating an enabled query over stale data counts as a miss even if the old value remains visible. Explicit `Refetch` and invalidation refreshes count as loads but do not add hits or misses.

In-progress work contributes to `Loads`, but its outcome and duration appear only after completion. Detached or canceled operations remain included even when their result is not installed. Already-started work can finish updating counters after `Close`. Manual `Remove` and `Clear` do not increment cleanup-cause counters.
