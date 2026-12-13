# Query invalidation and refresh

[简体中文](invalidation.zh-CN.md)

The message is cached for an hour. An editor changes it immediately. The confirmation screen must display the new text before it closes.

## Cache freshness and active subscriptions

Set the freshness window to one hour so that invalidation triggers the refresh.

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
defer client.Close()
var backend atomic.Value
backend.Store("initial")
load := func(context.Context) (string, error) {
	return backend.Load().(string), nil
}
query := soroi.Query(client, "message", load)
defer query.Close()
ctx := context.Background()
```

The subscription keeps this key eligible for a refresh. Waiting for the first load separates it from the later edit.

```go
before, err := soroi.Fetch(
	ctx,
	client,
	"message",
	load,
)
if err != nil {
	panic(err)
}
fmt.Println("before:", before)
```

## InvalidateAndWait behavior

After saving the message, the confirmation view uses `InvalidateAndWait` to wait for the active subscription to refresh before reading its snapshot.

```go
backend.Store("updated")
if _, err := client.InvalidateAndWait(ctx, "message"); err != nil {
	panic(err)
}
after := query.Snapshot().Data
fmt.Println("after:", after)
```

```text
before: initial
after: updated
```

`InvalidateAndWait` returns when the selected refreshes settle. A plain `Invalidate` starts eligible refreshes in the background. The previous message can remain readable during that time. Use `Remove` when displaying the old text is unacceptable.

<details>
<summary>Complete example · main.go</summary>

```go
package main

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main refreshes an observed value after a successful backend mutation.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
	defer client.Close()
	var backend atomic.Value
	backend.Store("initial")
	load := func(context.Context) (string, error) {
		return backend.Load().(string), nil
	}
	query := soroi.Query(client, "message", load)
	defer query.Close()
	ctx := context.Background()
	before, err := soroi.Fetch(
		ctx,
		client,
		"message",
		load,
	)
	if err != nil {
		panic(err)
	}
	fmt.Println("before:", before)

	backend.Store("updated")
	if _, err := client.InvalidateAndWait(ctx, "message"); err != nil {
		panic(err)
	}
	after := query.Snapshot().Data
	fmt.Println("after:", after)
}
```

</details>

## Per-key refresh results

The detail view subscribes to `message`. The summary has only a cached value. Replace the statements after `backend.Store("updated")` in the complete example with this code to invalidate both keys.

```go
if err := soroi.Set(client, "summary", "initial"); err != nil {
	panic(err)
}
results, err := client.InvalidateAndWait(ctx, []any{"message", "summary"})
for _, r := range results {
	fmt.Printf("%s refreshed=%t err=%v\n", r.Key, r.Refreshed, r.Err)
}
if err != nil {
	panic(err)
}
```

```text
before: initial
message refreshed=true err=<nil>
summary refreshed=false err=<nil>
```

The refresh for `message` completed after the save. The client marked `summary` stale and skipped the refresh because no enabled subscription supplies a loader. To update it immediately, call `Fetch` with a summary loader.

`RefetchNone` also produces `Refreshed: false` with a nil error. Canceling the wait lets the caller return while refreshes already started by the client can continue.

## Invalidation during a load and follow-up refreshes

A read starts at 9:00. At 9:01 the user saves a change and calls `Invalidate`. The old request finishes at 9:02. By default, invalidation leaves the request running and schedules no follow-up. A `Fetch` or `Refetch` that joins between 9:01 and 9:02 can return the old text. The resulting snapshot has `Stale` set to true.

With an enabled subscription, choose how the view should handle the write.

| What the view needs | Call |
| --- | --- |
| Keep the current text and allow a later read to refresh it | `Invalidate` with `RefetchNone` |
| Start a background refresh after the old request finishes | `Invalidate` with `RefetchAfterLoad: true` |
| Wait for a refresh started after the save | `InvalidateAndWait`, checking the error and each key’s `Refreshed` flag |

If the save operation can return before the view updates, schedule a background refresh. Replace the code after `backend.Store("updated")` in the complete example with this snippet. The loop represents the open view and keeps the subscription and client alive until the new message arrives.

```go
if err := client.Invalidate("message", soroi.InvalidateOptions{
	RefetchAfterLoad: true,
}); err != nil {
	panic(err)
}
for state := range query.Updates() {
	if state.Err != nil {
		panic(state.Err)
	}
	if state.HasData && !state.Stale && !state.Fetching {
		fmt.Println("after:", state.Data)
		break
	}
}
```

The example still prints `after: updated`. With no load in progress, the default `RefetchObserved` refreshes keys with enabled subscriptions immediately. Multiple follow-up requests during the original load schedule just one additional load. A second invalidation during the awaited refresh can return `ErrRefreshInvalidated`. A local `Set` can supersede it with `ErrRefreshSuperseded`. Check the current value before starting more work.

## Error handling

| Error | Condition |
| --- | --- |
| `ErrInvalidKey` | Nil target, nil predicate, or a nil or non-comparable key in a batch |
| `ErrClosed` | Client has been closed, including when the target would match no keys |
| `ErrRefreshInvalidated` | The awaited refresh was invalidated again while running |
| `ErrRefreshSuperseded` | A local `Set` or `Update` replaced the awaited refresh |
| `ErrExecutionReentry` | A waiting callback already holds the selected refresh budget |

The last three errors belong to `InvalidateAndWait`. Load and context errors are also returned through its per-key results. `Invalidate` remains non-waiting and reports selection errors only.

A nil or empty `[]any` batch succeeds on an open client. Other slice types are
not interpreted as batches and return `ErrInvalidKey`. Invalid batch keys are
rejected before any key is marked stale. Background refresh errors are reported
through query state, rather than returned by `Invalidate`.

[Choose targets by tag](query-tags.en-US.md) · [Restrict a refresh to a tenant](query-filters.en-US.md)
