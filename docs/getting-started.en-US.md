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
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main counts source reads across two views sharing one stock key.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()

	var reads atomic.Int32
	stock := func(context.Context) (int, error) {
		reads.Add(1)
		return 10, nil
	}

	for _, page := range []string{"product", "cart"} {
		n, err := soroi.Fetch(context.Background(), client, "stock:retro", stock)
		if err != nil {
			panic(err)
		}
		fmt.Println(page, n)
	}
	fmt.Println("source reads", reads.Load())
}
```

```text
product 10
cart 10
source reads 1
```

Both calls return 10. The line `source reads 1` shows that only the product page reached the source. The cart reads after the first call returns, so this demonstrates a cache hit.

## Client initialization and reuse

Create a `Client` at startup, pass it to both views, and close it at shutdown. Each client owns a local cache. With a new client per request, the cart would have to load the stock again.

## Data loader

`Fetch` infers `int` from the return type of `stock` and returns the count and an error. For a database query, pass the request context to `Fetch` and use the context that `stock` receives for the database call. Check the error before using the count. Zero can be a successful result.

## Query keys and cache hits

Both views identify the same inventory with `stock:retro` on one client. Each key binds to one result type. Include the shop or tenant in the [query key](query-filters.en-US.md#query-keys-and-tenant-isolation) when it affects stock.

**`StaleTime` defaults to zero.** The example sets it to one minute from the time the result is stored. Reads leave the deadline unchanged. Once the data becomes stale, the next `Fetch` requests data. Time passing alone starts no load.

## Cache reuse conditions

Make one change at a time and compare the last line of output.

| Change | Output | Reason |
| --- | --- | --- |
| Replace `time.Minute` with `0 * time.Minute` | `source reads 2` | With the default freshness window, the first result is immediately stale. |
| Replace the key with `"stock:retro:" + page` | `source reads 2` | The views now load the same inventory under different keys. |
| Return `0, nil` | `source reads 1` | Both views can use the cached zero count. |

Even with zero freshness, a second request that arrives before the first finishes can [share the active load](queries.en-US.md#request-deduplication-by-key).

<a id="subscriptions-and-batching"></a>

## Choosing an API by task

| Task | API |
| --- | --- |
| Wait for a single query result | [`Fetch`](#complete-example) |
| Inspect a local value or check freshness | [`Get` and `GetState`](cache.en-US.md#local-cache-reads-and-writes) |
| Warm the cache before the view opens | [`Prefetch`](query-options.en-US.md#conditional-loading-and-prefetching) |
| Keep the cart updated as stock changes | [`Query` and `Updates`](queries.en-US.md) |
| Store a known stock count locally | [`Set`](cache.en-US.md#local-cache-reads-and-writes) |
| Compute a new value from cached data | [`Update`](updates.en-US.md) |
| Submit a write and handle cache synchronization failures | [`Mutation`](mutations.en-US.md) |
| Mark data stale or wait for active subscriptions to refresh | [`Invalidate` and `InvalidateAndWait`](invalidation.en-US.md) |
| Batch reads for different products | [`Batcher` and `LoadMany`](batching.en-US.md) |
| Append the next page by cursor | [`InfiniteQuery`](infinite-queries.en-US.md) |

This example also works with `v0.3.2`. For examples using `GetState` or two return values from `Get`, check the [cache read API changes](versioning.en-US.md#cache-read-api-migration).
