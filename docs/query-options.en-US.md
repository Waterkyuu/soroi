# Query definitions and options

[简体中文](query-options.zh-CN.md)

A greeting is visible before the user signs in. Opening the view must make zero requests. Once the user is known, preload the greeting and let the view reuse it.

## Query definitions

The greeting definition specifies a key, a loader and a loading policy. It does not create a subscription.

```go
client := soroi.NewClient(soroi.Options{})
defer client.Close()
ctx := context.Background()
hour := time.Hour
calls := 0
definition, err := soroi.QueryDefinition("greeting", func(context.Context) (string, error) {
	calls++
	return "hello", nil
}, soroi.QueryOptions{Disable: true, StaleTime: &hour})
if err != nil {
	panic(err)
}
```

`QueryDefinition` infers `string` from the loader. It packages a key, a function and at most one `QueryOptions` value. A second options value returns `ErrTooManyOptions`. The client checks the key and type when used. Include the user ID in a personalized greeting key.

## Conditional loading and prefetching

The view subscribes before login. Once the user signs in, the application calls `Prefetch` to load the greeting and `Fetch` to read it.

```go
query := definition.Query(client)
defer query.Close()
fmt.Println("initial calls:", calls)
if err := definition.Prefetch(ctx, client); err != nil {
	panic(err)
}
value, err := definition.Fetch(ctx, client)
if err != nil {
	panic(err)
}
fmt.Println(value, "calls:", calls)
```

`Disable` suppresses automatic requests from this handle. `Prefetch` still loads the greeting, publishes it to the subscription, and returns only an error. `Fetch` reads the same fresh value. The pointer to `hour` overrides this definition's freshness without changing other keys.

## Reloading after invalidation

When the greeting changes, invalidate it even if the cached result is still within its one-hour freshness window.

```go
if err := client.Invalidate(definition.Key); err != nil {
	panic(err)
}
if _, err := definition.Fetch(ctx, client); err != nil {
	panic(err)
}
fmt.Println("refreshed calls:", calls)
```

```text
initial calls: 0
hello calls: 1
refreshed calls: 2
```

The disabled handle stays subscribed. Invalidation marks the result stale. The next explicit read performs the second load.

<details>
<summary>Complete example · main.go</summary>

```go
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main reuses a typed definition without creating a second cache or automatic loading.
func main() {
	client := soroi.NewClient(soroi.Options{})
	defer client.Close()
	ctx := context.Background()
	hour := time.Hour
	calls := 0
	definition, err := soroi.QueryDefinition("greeting", func(context.Context) (string, error) {
		calls++
		return "hello", nil
	}, soroi.QueryOptions{Disable: true, StaleTime: &hour})
	if err != nil {
		panic(err)
	}
	query := definition.Query(client)
	defer query.Close()
	fmt.Println("initial calls:", calls)
	if err := definition.Prefetch(ctx, client); err != nil {
		panic(err)
	}
	value, err := definition.Fetch(ctx, client)
	if err != nil {
		panic(err)
	}
	fmt.Println(value, "calls:", calls)
	if err := client.Invalidate(definition.Key); err != nil {
		panic(err)
	}
	if _, err := definition.Fetch(ctx, client); err != nil {
		panic(err)
	}
	fmt.Println("refreshed calls:", calls)
}
```

</details>

Change `hour := time.Hour` to `hour := time.Duration(0)` to match the client’s default freshness window. The prefetched value becomes stale immediately. The following `Fetch` loads it again. The second line becomes `hello calls: 2`, followed by `refreshed calls: 3` after invalidation.

## Subscription polling

This standalone `main.go` simulates a job service that reports more progress on each call. `RefetchInterval` schedules a refresh every three seconds even though each result stays fresh for a minute.

```go
package main

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main follows one job until the simulated service reports completion.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()

	var calls atomic.Int32
	load := func(context.Context) (int32, error) {
		return min(100, calls.Add(1)*40), nil
	}
	job := soroi.Query(client, "job:42", load, soroi.QueryOptions{
		RefetchInterval: 3 * time.Second,
	})
	defer job.Close()

	for state := range job.Updates() {
		if state.Err != nil {
			panic(state.Err)
		}
		if !state.HasData || state.Fetching {
			continue
		}
		fmt.Printf("progress: %d%%\n", state.Data)
		if state.Data == 100 {
			return
		}
	}
}
```

```text
progress: 40%
progress: 80%
progress: 100%
```

The first load starts immediately. The next two lines normally appear about three and six seconds later. During refresh the snapshot still holds the previous percentage, so the loop skips `Fetching` states to avoid printing it twice. At 100% the function returns and closes the handle. Slow consumers may miss intermediate states.

Only enabled subscriptions poll. `Fetch` and `Prefetch` ignore `RefetchInterval`. Setting `StaleTime` alone schedules no requests.

| What changes | Next refresh |
| --- | --- |
| A second subscriber requests 10 s | Both share the 3 s schedule. The oldest subscriber at the shortest interval supplies the loader. |
| The load is queued, running, or retrying | Skip this tick. No catch-up queue builds up. |
| Disable the 3 s handle | The 10 s handle starts a full interval. Closing the last enabled polling handle stops scheduling. |

Use `SetEnabled(false)` to pause. `Cancel`, `Remove` and `Clear` leave subscriptions in place. To change an interval, replace the handle.

## Retry policy and timeouts

In the complete greeting example, replace the lines from `calls := 0` through the end of the `QueryDefinition` call. Keep the error check that follows. The loader fails once and succeeds on the second attempt.

```go
calls := 0
retries := 1
timeout := 2 * time.Second
definition, err := soroi.QueryDefinition("greeting", func(context.Context) (string, error) {
	calls++
	if calls == 1 {
		return "", fmt.Errorf("greeting unavailable on attempt %d", calls)
	}
	return "hello", nil
}, soroi.QueryOptions{
	Disable:    true,
	StaleTime:  &hour,
	Retry:      &retries,
	Timeout:    &timeout,
	RetryDelay: func(int) time.Duration { return 100 * time.Millisecond },
})
```

```text
initial calls: 0
hello calls: 2
refreshed calls: 3
```

One retry lets `Prefetch` call the loader twice. The following `Fetch` hits the fresh result. The third call occurs only when the example invalidates the greeting and reads it again.

Both attempts share a two-second timeout. The 100 ms delay counts toward that budget and releases the execution slot. Joining an active load cannot extend the initiator’s timeout. Cancellation, deadline errors and `ErrQueueFull` bypass retries.

## Option inheritance and overrides

A nil pointer inherits the client setting. A pointer to zero explicitly selects zero, for example to turn off retries on one request. Configure `Definition.Tags` and `Definition.Shared` before passing the definition to other callers.

| Field | Type | Default | When set |
| --- | --- | --- | --- |
| `Disable` | `bool` | false | Wait for an explicit read or for the subscription to be enabled |
| `RefetchInterval` | `time.Duration` | No polling | A positive interval schedules refreshes for enabled subscriptions |
| `StaleTime` | `*time.Duration` | Inherit Client freshness | Calculate freshness from the data's `UpdatedAt`; zero means immediately stale |
| `Retry` | `*int` | Inherit Client retry count | Additional attempts after the first failure; zero or negative disables retries |
| `RetryIf` | `func(error) bool` | Inherit Client error filter | True permits an additional attempt, subject to the retry count and terminal errors |
| `RetryDelay` | `func(int) time.Duration` | Inherit Client retry delay | Return the delay before an additional attempt; numbering starts at 1 |
| `Timeout` | `*time.Duration` | Inherit Client load timeout | Bound the entire load, including queuing, execution, and retry delays; zero or negative adds no timeout |
| `Executor` | `*Executor` | nil, inherit Client budget | Use this shared budget for new loader attempts |
| `DisableExecutor` | `bool` | false | Skip the outer Client budget; takes precedence over `Executor` |

## Option validation and error handling

More than one configuration is reported as `ErrTooManyOptions`, which supports `errors.Is`. Rejected operations do not load data, register subscriptions or tags, invalidate local state, or call shared storage.

| Entry point | Error delivery |
| --- | --- |
| `Fetch`, `Prefetch`, and invalidation methods | Returned error |
| `Query` | Failed handle: `Snapshot().Err`, initial `Updates()` state, and `Refetch` |
| `Mutation` | Failed handle: `Snapshot().Err`, initial `Updates()` state, and `Mutate` |
| `QueryDefinition` | Immediately returns a zero `Definition[V]` and `ErrTooManyOptions` from the constructor |

Invalid query and mutation handles publish one error state and close their update channels. `QueryDefinition` reports configuration errors directly at construction. Check its returned error before setting fields or calling methods; definitions have no retained constructor error.

## Option precedence for shared requests

A new load uses its initiator's loader, retry settings, timeout, and execution budget. Later same-key calls do not replace them. A joiner's context can end its own wait, but its `Timeout` setting applies only to new loads it initiates.

Automatic refresh after invalidation uses the oldest still-enabled handle's configuration. After that handle closes or is disabled, the next enabled handle supplies future automatic refreshes. Manual `Refetch` uses the current handle's configuration when starting a new load.

[Limit concurrent attempts](execution.en-US.md) · [Choose a cache lifetime](cache.en-US.md)
