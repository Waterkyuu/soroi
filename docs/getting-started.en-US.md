# Getting started

[简体中文](getting-started.zh-CN.md)

The product page and cart both display the stock of the Retro skateboard. Each calls `Fetch` once. Within the one-minute freshness window, the two reads require just one call to the source.

## Complete example

Run this `main.go` in a Go 1.22+ module that depends on `github.com/Waterkyuu/soroi`. The loader returns a fixed count in place of an inventory service.

```go
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main shows how a cart reuses the product page’s fresh stock count.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()

	stock := func(context.Context) (int, error) {
		return 10, nil
	}

	for _, page := range []string{"product", "cart"} {
		n, err := soroi.Fetch(context.Background(), client, "stock:retro", stock)
		if err != nil {
			panic(err)
		}
		fmt.Println(page, n)
	}
	stats := client.Stats()
	fmt.Printf("loads=%d hits=%d merged=%d\n", stats.Loads, stats.CacheHits, stats.MergedRequests)
}
```

```text
product 10
cart 10
loads=1 hits=1 merged=0
```

The product page starts one load (`loads=1`). The cart finds fresh data (`hits=1`). The two reads run in sequence, so neither joins an active request (`merged=0`).

## Client initialization and reuse

Create a `Client` at startup, pass it to both views, and close it at shutdown. Each client owns a local cache. With a new client per request, the cart would have to load the stock again.

## Data loader

`Fetch` infers `int` from the return type of `stock` and returns the count and an error. For a database query, pass the request context to `Fetch` and use the context that `stock` receives for the database call. Check the error before using the count. Zero can be a successful result.

## Query keys and cache hits

Both views identify the same inventory with `stock:retro` on one client. Each key binds to one result type. Include the shop or tenant in the [query key](query-filters.en-US.md#query-keys-and-tenant-isolation) when it affects stock.

**`StaleTime` defaults to zero.** The example sets it to one minute from the time the result is stored. Reads leave the deadline unchanged. Once the data becomes stale, the next `Fetch` requests data. Time passing alone starts no load.

## Cache reuse conditions

Start from the original example for each change. Compare the [client statistics](observability.en-US.md#cache-hit-and-load-statistics) on the last line.

| Change | Output | Reason |
| --- | --- | --- |
| Replace `time.Minute` with `0 * time.Minute` | `loads=2 hits=0 merged=0` | With the default freshness window, the first result is immediately stale. |
| Replace the key with `"stock:retro:" + page` | `loads=2 hits=0 merged=0` | The views now load the same inventory under different keys. |
| Return `0, nil` | `loads=1 hits=1 merged=0` | Both views can use the cached zero count. |

A second request that arrives before the first finishes can [share the active load](queries.en-US.md#request-deduplication-by-key) even with zero freshness. The counters then read `loads=1 hits=0 merged=1`.

<a id="subscriptions-and-batching"></a>

## Choosing an API by task

| Task | API |
| --- | --- |
| Read once, reusing fresh data when available | [`Fetch`](#complete-example) |
| Inspect a local value or check freshness | [`Get` and `GetState`](cache.en-US.md#local-cache-reads-and-writes) |
| Warm the cache before the view opens | [`Prefetch`](query-options.en-US.md#conditional-loading-and-prefetching) |
| Keep the cart updated as stock changes | [`Query` and `Updates`](queries.en-US.md#initial-cache-state-and-subscriptions) |
| Store a known stock count locally | [`Set`](cache.en-US.md#local-cache-reads-and-writes) |
| Compute a new value from cached data | [`Update`](updates.en-US.md#immutable-updates) |
| Submit a write and handle cache synchronization failures | [`Mutation`](mutations.en-US.md#mutation-and-synchronization-errors) |
| Mark data stale or wait for active subscriptions to refresh | [`Invalidate` and `InvalidateAndWait`](invalidation.en-US.md#invalidation-during-a-load-and-follow-up-refreshes) |
| Load known product IDs in input order | [`Batcher` and `LoadMany`](batching.en-US.md#bulk-requests-and-result-ordering) |
| Append the next page by cursor | [`InfiniteQuery`](infinite-queries.en-US.md#page-appends-and-accumulated-results) |

This example also works with `v0.3.2`. For examples using `GetState` or two return values from `Get`, check the [cache read API changes](versioning.en-US.md#cache-read-api-migration).
