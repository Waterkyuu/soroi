# Executors and concurrency control

[简体中文](execution.zh-CN.md)

The backend has one available connection. While product 42 occupies it, the executor rejects the load for product 43 before it reaches the database.

## Concurrency limits and queue capacity

Set `MaxConcurrent` to one and disable queuing with `MaxQueued: 0`.

```go
budget, err := soroi.NewExecutor(soroi.ExecutionOptions{
	MaxConcurrent: 1,
	MaxQueued:     0,
})
if err != nil {
	panic(err)
}
client := soroi.NewClient(soroi.Options{
	Executor:  budget,
	StaleTime: time.Minute,
})
defer client.Close()
```

`NewExecutor` validates the limits before any requests start. Pass the same object to every client sharing the constrained backend. Two separately constructed executors each have their own allowance.

## Execution slot allocation

The loader for product 42 waits for a signal on `release`, holding the only execution slot.

```go
started := make(chan struct{})
release := make(chan struct{})
loadFirst := func(ctx context.Context) (string, error) {
	close(started)
	select {
	case <-release:
		return "product 42", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
first := soroi.Query(client, "product:42", loadFirst)
defer first.Close()
<-started
```

`started` signals that the callback actually acquired capacity. `release` stands in for the database response. Channels let the example reproduce contention without guessing how long a query takes.

## Queue saturation and request rejection

Product 43 has a different key and requires its own execution slot.

```go
_, err = soroi.Fetch(
	context.Background(),
	client,
	"product:43",
	func(context.Context) (string, error) { return "product 43", nil },
)
fmt.Println("second rejected:", errors.Is(err, soroi.ErrQueueFull))
fmt.Println("active:", budget.Stats().Active)
```

A second reader of 42 would join the first load. The different key needs its own slot. With `MaxQueued: 0`, admission fails with `ErrQueueFull`. An HTTP handler can translate it to 503. The library does not retry that rejection.

## Execution slot release

Closing `release` allows the first load to finish. Check the active, queued and rejected counts after it completes.

```go
close(release)
value, err := soroi.Fetch(context.Background(), client, "product:42", loadFirst)
if err != nil {
	panic(err)
}
fmt.Println("first:", value)
stats := budget.Stats()
fmt.Printf("finished: active=%d queued=%d rejected=%d\n", stats.Active, stats.Queued, stats.Rejected)
```

```text
second rejected: true
active: 1
first: product 42
finished: active=0 queued=0 rejected=1
```

<details>
<summary>Complete example · main.go</summary>

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main rejects a second product load while the only execution slot is occupied.
func main() {
	budget, err := soroi.NewExecutor(soroi.ExecutionOptions{
		MaxConcurrent: 1,
		MaxQueued:     0,
	})
	if err != nil {
		panic(err)
	}
	client := soroi.NewClient(soroi.Options{
		Executor:  budget,
		StaleTime: time.Minute,
	})
	defer client.Close()

	started := make(chan struct{})
	release := make(chan struct{})
	loadFirst := func(ctx context.Context) (string, error) {
		close(started)
		select {
		case <-release:
			return "product 42", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	first := soroi.Query(client, "product:42", loadFirst)
	defer first.Close()
	<-started

	_, err = soroi.Fetch(
		context.Background(),
		client,
		"product:43",
		func(context.Context) (string, error) { return "product 43", nil },
	)
	fmt.Println("second rejected:", errors.Is(err, soroi.ErrQueueFull))
	fmt.Println("active:", budget.Stats().Active)

	close(release)
	value, err := soroi.Fetch(context.Background(), client, "product:42", loadFirst)
	if err != nil {
		panic(err)
	}
	fmt.Println("first:", value)
	stats := budget.Stats()
	fmt.Printf("finished: active=%d queued=%d rejected=%d\n", stats.Active, stats.Queued, stats.Rejected)
}
```

</details>

## Executor scope

Use the budget at the boundary that actually contacts the constrained service. With ten keys in one bulk call, attach it to `BatchOptions.Executor`. If the client already uses that executor, set `QueryOptions{DisableExecutor: true}` on the batched queries so keys can collect before a slot is acquired.

| Configuration field | Scope | Default behavior |
| --- | --- | --- |
| `Options.Executor` | Each Client loader attempt | nil, unrestricted execution |
| `QueryOptions.Executor` | Loads initiated by this call or handle | nil, inherits the Client Executor |
| `QueryOptions.DisableExecutor` | Skip the outer Client loader budget | false, retain inheritance or override |
| `MutationOptions.Executor` | Mutation business write callback | nil, inherits the Client Executor |
| `BatchOptions.Executor` | Actual bulk callback after collection | nil, unrestricted execution |

Never acquire the same budget again inside a callback holding it. Pass the supplied context through nested calls so soroi can detect `ErrExecutionReentry`. A queue is FIFO. Queue time consumes the timeout, and a canceled callback keeps its slot until it returns.

## Execution and queue statistics

`budget.Stats()` reports the entire shared budget rather than one Client's usage.

| Field | Meaning |
| --- | --- |
| `Active` | Allocated slots, including callbacks that have not returned after cancellation |
| `Queued` | Current waiters; briefly includes canceled work until cleanup finishes |
| `Rejected` | Cumulative arrivals rejected with `ErrQueueFull` because capacity was full |

A slot handed to a waiter already counts as `Active`. In this example, `Active` is 1 while the first load is running and 0 after it finishes.

Client `Stats().Loads` counts logical per-key loads, including waiting or rejected loads. `Retries` and diagnostic `Attempts` count Client loader callbacks actually entered; rejection before the first invocation has zero attempts. Per-key Fetcher calls do not equal bulk backend calls. Mutations are not included in Client query statistics.

## Errors and limits

| Condition | Error |
| --- | --- |
| Non-positive `MaxConcurrent` or negative `MaxQueued` | `ErrInvalidExecutionOptions` |
| Running and queue capacity both full | `ErrQueueFull` |
| Callback context already holds the requested budget | `ErrExecutionReentry` |
| Context canceled or expired while queued | `context.Canceled` or `context.DeadlineExceeded` |

Executor limits simultaneous callbacks and waiting work, not requests per second. It provides no persistent job queue and does not bound cached bytes, subscriptions, keys in batch collection windows, or transient goroutines. Client settings still control cache capacity and retention.

[Measure cache decisions](observability.en-US.md)
