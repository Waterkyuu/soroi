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

Replace the wait above with this version to distinguish skipped, completed and failed refreshes. For a list of keys, pass `[]any{"message", "summary"}` as the target.

```go
results, err := client.InvalidateAndWait(ctx, "message")
for _, r := range results {
	fmt.Println(r.Key, r.Refreshed, r.Err)
}
if err != nil {
	panic(err)
}
```

`Refreshed == false` with a nil error means there was no eligible observer or `RefetchNone` suppressed the refresh. With only a previous `Fetch`, a later explicit read will reload the stale value. Canceling the wait releases this caller. Other observers can keep the load alive.

## Invalidation during a load and follow-up refreshes

A read starts at 9:00. At 9:01 the editor commits a change and invalidates the key. The original response arrives at 9:02. By default it can appear as stale data. Its arrival alone cannot confirm the edit.

```go
if err := client.Invalidate("message", soroi.InvalidateOptions{
	RefetchAfterLoad: true,
}); err != nil {
	panic(err)
}
```

Use this alternative for a background update. Repeated invalidations in the same load share a pending follow-up. When the caller needs a receipt, use `InvalidateAndWait`. A second invalidation during the awaited refresh can return `ErrRefreshInvalidated`. A local `Set` can supersede it with `ErrRefreshSuperseded`. Check the current value before starting more work.

| Mode | Behavior |
| --- | --- |
| `RefetchObserved` | Default and zero value: refresh keys with enabled handles |
| `RefetchNone` | Mark stale without starting new work |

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
