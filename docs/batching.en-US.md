# Automatic batching and bulk loading

[简体中文](batching.zh-CN.md)

A product grid asks for `43, 42, 43, 99`. The backend accepts two distinct IDs per request. Product 99 is missing. The UI still needs four rows in that exact order.

## Batch loaders and per-key results

The bulk endpoint receives distinct product IDs. The callback records a value or an error for each ID.

```go
var calls atomic.Int32
products, err := soroi.NewBatcher(
	context.Background(),
	func(_ context.Context, ids []int) (map[int]soroi.BatchResult[string], error) {
		calls.Add(1)
		results := make(map[int]soroi.BatchResult[string], len(ids))
		for _, id := range ids {
			if id == 99 {
				results[id] = soroi.BatchResult[string]{Err: errors.New("product not found")}
				continue
			}
			results[id] = soroi.BatchResult[string]{Data: fmt.Sprintf("product %d", id)}
		}
		return results, nil
	},
	soroi.BatchOptions{Wait: time.Hour, MaxBatchSize: 2},
)
if err != nil {
	panic(err)
}
defer products.Close()
```

`NewBatcher` infers integer keys and string values from the callback. It creates a collector without contacting the source. The callback uses a map so the backend can return rows in any order. Mark a missing product with its own `Err`. A callback-level error fails the entire batch.

## Bulk requests and result ordering

Pass the grid’s entire ID list to `LoadMany`, including both occurrences of 43. Each result corresponds to the same position in the input.

```go
ids := []int{43, 42, 43, 99}
results := products.LoadMany(context.Background(), ids)
for index, result := range results {
	if result.Err != nil {
		fmt.Printf("%d: %v\n", ids[index], result.Err)
		continue
	}
	fmt.Printf("%d: %s\n", ids[index], result.Data)
}
fmt.Printf("bulk calls: %d\n", calls.Load())
```

```text
43: product 43
42: product 42
43: product 43
99: product not found
bulk calls: 2
```

The two rows for 43 share a lookup. `LoadMany` splits three distinct keys into two batches and dispatches the final partial batch without waiting an hour. The deliberately long `Wait` makes that behavior visible. Use a short collection window for independent `Load` calls.

The [GraphQL DataLoader example](../examples/server/) collects six stock fields in one request before calling `LoadMany`. The bulk callback receives three distinct SKUs and all six fields get their results in input order.

<details>
<summary>Complete example · main.go</summary>

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main loads known product IDs and prints outcomes in input order.
func main() {
	var calls atomic.Int32
	products, err := soroi.NewBatcher(
		context.Background(),
		func(_ context.Context, ids []int) (map[int]soroi.BatchResult[string], error) {
			calls.Add(1)
			results := make(map[int]soroi.BatchResult[string], len(ids))
			for _, id := range ids {
				if id == 99 {
					results[id] = soroi.BatchResult[string]{Err: errors.New("product not found")}
					continue
				}
				results[id] = soroi.BatchResult[string]{Data: fmt.Sprintf("product %d", id)}
			}
			return results, nil
		},
		soroi.BatchOptions{Wait: time.Hour, MaxBatchSize: 2},
	)
	if err != nil {
		panic(err)
	}
	defer products.Close()

	ids := []int{43, 42, 43, 99}
	results := products.LoadMany(context.Background(), ids)
	for index, result := range results {
		if result.Err != nil {
			fmt.Printf("%d: %v\n", ids[index], result.Err)
			continue
		}
		fmt.Printf("%d: %s\n", ids[index], result.Data)
	}
	fmt.Printf("bulk calls: %d\n", calls.Load())
}
```

</details>

## Automatic batching across queries

Two cards ask for 42 and 43 without knowing about each other. This second program creates a shared client and a batcher that prints the actual IDs at the source.

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
var calls atomic.Int32
products, err := soroi.NewBatcher(
	context.Background(),
	func(_ context.Context, ids []int) (map[int]soroi.BatchResult[string], error) {
		calls.Add(1)
		sort.Ints(ids)
		fmt.Printf("bulk load: %v\n", ids)
		results := make(map[int]soroi.BatchResult[string], len(ids))
		for _, id := range ids {
			results[id] = soroi.BatchResult[string]{Data: fmt.Sprintf("product %d", id)}
		}
		return results, nil
	},
	soroi.BatchOptions{Wait: time.Hour, MaxBatchSize: 2},
)
if err != nil {
	panic(err)
}
defer products.Close()
```

```go
first := soroi.Query(client, "product:42", products.Fetcher(42))
defer first.Close()
second := soroi.Query(client, "product:43", products.Fetcher(43))
defer second.Close()
```

`Fetcher(42)` adapts one key to the loader signature. Start both subscriptions before waiting. Two sequential blocking reads would never meet in the collection window. A later `Fetch` for 42 can skip the batcher entirely.

```text
bulk load: [42 43]
product 42
product 43
cached: product 42; bulk calls: 1
```

<details>
<summary>Complete example · main.go</summary>

```go
package main

import (
	"context"
	"fmt"
	"sort"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main groups different query keys and reuses their individually cached results.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	var calls atomic.Int32
	products, err := soroi.NewBatcher(
		context.Background(),
		func(_ context.Context, ids []int) (map[int]soroi.BatchResult[string], error) {
			calls.Add(1)
			sort.Ints(ids)
			fmt.Printf("bulk load: %v\n", ids)
			results := make(map[int]soroi.BatchResult[string], len(ids))
			for _, id := range ids {
				results[id] = soroi.BatchResult[string]{Data: fmt.Sprintf("product %d", id)}
			}
			return results, nil
		},
		soroi.BatchOptions{Wait: time.Hour, MaxBatchSize: 2},
	)
	if err != nil {
		panic(err)
	}
	defer products.Close()

	first := soroi.Query(client, "product:42", products.Fetcher(42))
	defer first.Close()
	second := soroi.Query(client, "product:43", products.Fetcher(43))
	defer second.Close()
	for _, handle := range []*soroi.QueryHandle[string]{first, second} {
		for state := range handle.Updates() {
			if state.Err != nil {
				panic(state.Err)
			}
			if state.HasData && !state.Fetching {
				fmt.Println(state.Data)
				break
			}
		}
	}
	value, err := soroi.Fetch(context.Background(), client, "product:42", products.Fetcher(42))
	if err != nil {
		panic(err)
	}
	fmt.Printf("cached: %s; bulk calls: %d\n", value, calls.Load())
}
```

</details>

## Batch windows and size limits

A 5 ms window on a 100 ms query leaves at most 95 ms after a full wait. Put an `Executor` around the bulk callback when the backend limits bulk requests. Never let requests from different permission scopes share one unscoped product ID.

| API | Contract |
| --- | --- |
| `NewBatcher(ctx, load, options)` | Creates a batcher whose lifetime is owned by `ctx`, using the supplied bulk callback |
| `Load(ctx, key)` | Creates or joins a key's load and waits for its result |
| `LoadMany(ctx, keys)` | Registers known keys, dispatches queued work immediately, and returns ordered per-position outcomes |
| `Fetcher(key)` | Returns a loader for existing query APIs without starting work |
| `Close()` | Releases waiters and cancels active batches; repeated calls are harmless |

| `BatchOptions` field | Default or constraint | Contract |
| --- | --- | --- |
| `Wait` | Zero means 0; cannot be negative | Starts with the first unique key in an empty window; zero adds no intentional collection delay |
| `MaxBatchSize` | Must be positive; no default | Maximum unique keys per batch; reaching it dispatches immediately |
| `Executor` | nil by default | Optional shared limit for active and queued bulk callbacks |

## Missing results and request cancellation

An ID missing from the returned map produces `ErrBatchResultMissing`. Distinguish that protocol error from product 99, whose error is intentional. A canceled waiter need not cancel a batch serving other rows.

## Error handling

| Condition | Error or outcome |
| --- | --- |
| Nil bulk callback | `ErrNoFetcher` |
| Negative `Wait` or non-positive `MaxBatchSize` | `ErrInvalidBatchOptions` |
| Parent context canceled before construction | Parent context error |
| Nil, dynamically non-comparable, or non-reflexive key such as NaN | `ErrInvalidKey` |
| Successful response omits a requested key | Wrapped `ErrBatchResultMissing` |
| Caller cancellation or deadline | `context.Canceled` or `context.DeadlineExceeded` |
| Explicitly closed batcher | `ErrBatcherClosed` |
| Full execution budget and queue | `ErrQueueFull` for every key in the rejected batch |
| Whole-callback or per-key application failure | Corresponding application error |

Use `errors.Is` to inspect library and application errors. Passing a single-object callback instead of a `BatchFunc` produces a Go compile-time type mismatch. There is no runtime discovery or automatic single-object fallback.

## Batch loader lifecycle

The constructor context supplies callback values, deadlines, and cancellation. Individual callers control their own wait without passing their values or deadlines into the shared callback.

- Canceling one caller preserves other callers. A queued key is removed once all its waiters leave.
- An active callback is canceled when every key in its batch loses its waiters.
- `Close()` releases waiters with `ErrBatcherClosed` and cancels active callbacks without waiting for callbacks that ignore cancellation.
- Parent cancellation releases waiters with the parent's context error.
- Results arriving after abandonment or closure are discarded.

Use separate batchers for data sources and authorization scopes. Client and batch keys must include identity and query parameters that affect results, rather than relying on an individual caller's private context. Treat shared results as immutable.

## Batching and cache policy

The Client owns freshness, retries, and per-key load timeouts. Collection waiting counts toward the key's timeout. Failed keys can enter later retry batches without reloading successful keys.

`ErrBatcherClosed` is terminal for Client loads, including wrapped errors. Closing a batcher ends affected loads without retry attempts, backoff, or calls to `RetryIf`. Further backend work requires a new batcher; retrying a closed scheduler cannot recover.

Invalidation can refresh several observed keys through one batcher. Invalidating one key does not invalidate others that shared its batch. `Set`, `Remove`, and cancellation retain protection against late results overwriting newer state.

`Stats()` and [diagnostic events](events.en-US.md) count per-key loads, not bulk callbacks or database calls. Count actual bulk invocations inside the business callback when needed.

`ErrQueueFull` is also terminal for the current Client load, including wrapped errors, and bypasses `RetryIf`. Batch admission failure does not invoke the bulk callback.

When the Client and Batcher share an Executor, use `QueryOptions{DisableExecutor: true}` for batched queries. Ordinary queries retain the Client budget, while bulk callbacks acquire the Batcher budget. Without this override, an outer callback holding the same budget receives `ErrExecutionReentry` before batch collection; the Client does not retry it. See [execution budgets](execution.en-US.md) for context propagation requirements.

[Bound source concurrency](execution.en-US.md)
