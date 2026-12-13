# Query subscriptions and state

[简体中文](queries.zh-CN.md)

When the last board sells, the open cart needs to update the stock count from one to zero. The checkout response already contains the remaining quantity.

## Initial cache state and subscriptions

Store the known quantity with `Set`, then subscribe the cart to the same key with `Query`.

```go
client := soroi.NewClient(soroi.Options{})
defer client.Close()
if err := soroi.Set(client, "stock:retro", 1); err != nil {
	panic(err)
}
load := func(context.Context) (int, error) { return 0, nil }
cart := soroi.Query(client, "stock:retro", load, soroi.QueryOptions{Disable: true})
defer cart.Close()
fmt.Println("before", cart.Snapshot().Data)
```

`Query` returns a handle immediately. `Disable: true` keeps this view subscribed without starting the loader. `Snapshot()` reads the current state synchronously. The handle belongs to the view and closes before the client.

## Cache writes and subscriber notifications

After checkout succeeds, publish the remaining quantity. The cart receives the sold-out state through `Updates()`.

```go
if err := soroi.Set(client, "stock:retro", 0); err != nil {
	panic(err)
}
for state := range cart.Updates() {
	if state.Err != nil {
		panic(state.Err)
	}
	if state.HasData && state.Data == 0 {
		fmt.Println("after", state.Data)
		break
	}
}
```

```text
before 1
after 0
```

Check `HasData` before using `Data`. A missing value and a sold-out product both have the Go zero value. `Updates()` delivers the latest state and may skip intermediate states. Use the snapshot to draw a screen, not to count orders.

<details>
<summary>Complete example · main.go</summary>

```go
package main

import (
	"context"
	"fmt"

	"github.com/Waterkyuu/soroi"
)

// main publishes a sold-out state to a cart without reading the source.
func main() {
	client := soroi.NewClient(soroi.Options{})
	defer client.Close()
	if err := soroi.Set(client, "stock:retro", 1); err != nil {
		panic(err)
	}
	load := func(context.Context) (int, error) { return 0, nil }
	cart := soroi.Query(client, "stock:retro", load, soroi.QueryOptions{Disable: true})
	defer cart.Close()
	fmt.Println("before", cart.Snapshot().Data)

	if err := soroi.Set(client, "stock:retro", 0); err != nil {
		panic(err)
	}
	for state := range cart.Updates() {
		if state.Err != nil {
			panic(state.Err)
		}
		if state.HasData && state.Data == 0 {
			fmt.Println("after", state.Data)
			break
		}
	}
}
```

</details>

## Automatic loading and manual refresh

With the same handle, enable automatic loading after sign-in. The loader in this example returns zero. `Refetch` explicitly requests a refresh and waits for the shared result. It also works when automatic loading is disabled.

```go
if err := cart.SetEnabled(true); err != nil {
	panic(err)
}
n, err := cart.Refetch(context.Background())
if err != nil {
	panic(err)
}
fmt.Println(n)
```

`Pending` with no data calls for a placeholder. When `Fetching` and `HasData` are both true, keep the previous count visible. A refresh can fail while a usable value remains. Show the error alongside that count.

## Multiple subscriptions and combined results

A title needs a `string` and a count needs an `int`. Each key has its own type. Insert this after the sale, before `main` returns. `QueryDefinition` describes each load without executing it.

```go
name, err := soroi.QueryDefinition("name:retro", func(context.Context) (string, error) {
	return "Retro", nil
})
if err != nil {
	panic(err)
}
count, err := soroi.QueryDefinition("stock:retro", load)
if err != nil {
	panic(err)
}
specs := []soroi.QuerySpec{name, count}
```

`Queries(client, specs...)` returns a `QueriesHandle` with snapshots in input order, even if the inventory finishes first. For a view that needs only one label, project those states with `QueriesWithCombine`.

```go
label := soroi.QueriesWithCombine(client, func(s []soroi.Snapshot[any]) string {
	if s[0].Err != nil || s[1].Err != nil {
		return "unavailable"
	}
	if !s[0].HasData || !s[1].HasData {
		return "loading"
	}
	return fmt.Sprint(s[0].Data, " · ", s[1].Data)
}, specs...)
defer label.Close()
for value := range label.Updates() {
	if value != "loading" {
		fmt.Println(value)
		break
	}
}
```

The final label is `Retro · 0`. Keep the projection pure and fast. Each member refreshes independently. To change the set of keys, close the group and create another.

## Query snapshot fields

| Field | Meaning |
| --- | --- |
| `Data` | Current or retained previous data |
| `HasData` | Distinguishes usable zero values from absent data |
| `Status` | `Idle`, `Pending`, `Success`, or `Error` |
| `Err` | Latest failure; previous usable data can remain available |
| `Stale` | Missing, expired, or explicitly invalidated data |
| `Fetching` | Active initial load or background refresh |
| `UpdatedAt` | Last installation of usable data |
| `ExpiresAt` | Absolute freshness deadline; zero after invalidation |

`Pending` means an initial request is running without old data. A disabled missing query is `Idle`. Result status and request activity are separate: background refresh can be `Success` with `Fetching: true`. Becoming stale does not itself start a request or publish a timed update; this is not polling.

For periodic refreshes, set a positive `QueryOptions.RefetchInterval`. Polling runs while an enabled polling subscriber remains and reuses this state channel. See [subscription polling](query-options.en-US.md#subscription-polling) for interval configuration and subscription lifecycle rules.

## Request deduplication by key

In [Getting started](getting-started.en-US.md#cache-reuse-conditions), the cart reads after the product page finishes loading. This standalone program subscribes both views to `stock:retro` during a single load. A channel holds back the result until both subscriptions exist, so the example works independently of network timing.

```go
package main

import (
	"context"
	"fmt"

	"github.com/Waterkyuu/soroi"
)

// main keeps one stock request active until the second view joins it.
func main() {
	client := soroi.NewClient(soroi.Options{})
	defer client.Close()

	release := make(chan struct{})
	stock := func(ctx context.Context) (int, error) {
		select {
		case <-release:
			return 10, nil
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	product := soroi.Query(client, "stock:retro", stock)
	defer product.Close()
	cart := soroi.Query(client, "stock:retro", stock)
	defer cart.Close()
	close(release)

	for state := range cart.Updates() {
		if state.Err != nil {
			panic(state.Err)
		}
		if state.HasData {
			fmt.Println("cart", state.Data)
			break
		}
	}
	stats := client.Stats()
	fmt.Printf("loads=%d hits=%d merged=%d\n", stats.Loads, stats.CacheHits, stats.MergedRequests)
}
```

```text
cart 10
loads=1 hits=0 merged=1
```

The cart joins the product page’s load, incrementing `MergedRequests`. Neither subscription finds fresh data, so `CacheHits` stays at zero. With the default zero `StaleTime`, a subsequent `Fetch` after completion starts a new load.

If checkout invalidates the key during a load, the default `Invalidate` marks that load’s result stale. A `Fetch` or `Refetch` that joins it can still return the pre-checkout count. To wait for a refresh started after the write, keep the subscription enabled, call [`InvalidateAndWait`](invalidation.en-US.md#per-key-refresh-results), and check `Refreshed` for each key.

## Subscription cleanup and request cancellation

Call `cart.Close()` when the view exits. For a continuous `Updates()` loop, close the handle from the exit handler so the loop can finish. Other views can still finish their work. A caller joining an in-flight request can cancel its own wait. The initiating `Fetch` or `Refetch` supplies the load context, while the client owns automatic loads. Pass the received context to the database or HTTP client. `client.Cancel(key)` targets the shared load.

After closing the cart, `cart.Refetch(ctx)` returns `ErrQueryClosed`. Open a new handle when the view returns.

[Poll while the view is open](query-options.en-US.md) · [Append another page](infinite-queries.en-US.md)
