# Cache operations and lifecycle

[简体中文](cache.zh-CN.md)

The local cache supports direct reads and writes. In a product search with room for two entries, access order determines which entry is evicted and data age limits how long a retained value remains available.

## Local cache reads and writes

Use `Set` to store a known value. A successful `Get` reports availability, so the value can still be stale. Use `GetState` directly when you need freshness or the last load error. Neither read starts a load.

If `Get` returns a single value in your module, see [cache read API migration](versioning.en-US.md#cache-read-api-migration).

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
if err := soroi.Set(client, "greeting", "hello"); err != nil {
	panic(err)
}

if value, ok := soroi.Get[string](client, "greeting"); ok {
	fmt.Println("cached:", value)
}
state := soroi.GetState[string](client, "greeting")
fmt.Println("has data:", state.HasData)
```

```text
cached: hello
has data: true
```

`Set` records the typed value and publishes it to subscribers. `Get[string]` needs the type because there is no loader to infer it from. Check `ok` even for a zero value. `GetState` also reports `Stale`, `Fetching` and `Err`. All three are local operations.

<details>
<summary>Complete example · main.go</summary>

```go
package main

import (
	"fmt"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main reads a cached value and inspects its query state.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	if err := soroi.Set(client, "greeting", "hello"); err != nil {
		panic(err)
	}

	if value, ok := soroi.Get[string](client, "greeting"); ok {
		fmt.Println("cached:", value)
	}
	state := soroi.GetState[string](client, "greeting")
	fmt.Println("has data:", state.HasData)
}
```

</details>

## Capacity limits and LRU eviction

This independent example injects a clock to make time visible without sleeping. Use the default clock in an application.

```go
now := time.Unix(0, 0)
client := soroi.NewClient(soroi.Options{
	StaleTime:  time.Minute,
	MaxEntries: 2,
	MaxAge:     10 * time.Minute,
	Clock:      func() time.Time { return now },
})
defer client.Close()
```

```go
if err := soroi.Set(client, "a", "first"); err != nil {
	panic(err)
}
if err := soroi.Set(client, "b", "second"); err != nil {
	panic(err)
}
_, _ = soroi.Get[string](client, "a")
if err := soroi.Set(client, "c", "third"); err != nil {
	panic(err)
}
```

Reading A makes B the least recently used entry. Inserting C evicts B. `MaxEntries` bounds retained results and errors by count, not bytes. An active subscription survives eviction.

```go
fmt.Println(
	"retained:",
	soroi.GetState[string](client, "a").HasData,
	soroi.GetState[string](client, "b").HasData,
	soroi.GetState[string](client, "c").HasData,
)
now = now.Add(10 * time.Minute)
fmt.Println("over age:", soroi.GetState[string](client, "a").HasData,
	soroi.GetState[string](client, "c").HasData)
```

```text
retained: true false true
over age: false false
```

<details>
<summary>Complete example · main.go</summary>

```go
package main

import (
	"fmt"
	"time"

	soroi "github.com/Waterkyuu/soroi"
)

// main demonstrates LRU eviction and maximum data age with a deterministic clock.
func main() {
	now := time.Unix(0, 0)
	client := soroi.NewClient(soroi.Options{
		StaleTime:  time.Minute,
		MaxEntries: 2,
		MaxAge:     10 * time.Minute,
		Clock:      func() time.Time { return now },
	})
	defer client.Close()
	if err := soroi.Set(client, "a", "first"); err != nil {
		panic(err)
	}
	if err := soroi.Set(client, "b", "second"); err != nil {
		panic(err)
	}
	_, _ = soroi.Get[string](client, "a")
	if err := soroi.Set(client, "c", "third"); err != nil {
		panic(err)
	}
	fmt.Println(
		"retained:",
		soroi.GetState[string](client, "a").HasData,
		soroi.GetState[string](client, "b").HasData,
		soroi.GetState[string](client, "c").HasData,
	)
	now = now.Add(10 * time.Minute)
	fmt.Println("over age:", soroi.GetState[string](client, "a").HasData,
		soroi.GetState[string](client, "c").HasData)
}
```

</details>

## Freshness, idle eviction, and maximum age

| Setting | With this value | At the boundary |
| --- | --- | --- |
| `StaleTime` | 1 min | `Fetch` needs a refresh. `Get` can still return the old value. No timer starts a request. |
| `GCTime` | 5 min | An inactive entry becomes eligible for cleanup. Reads, writes, loads and subscriptions affect idleness. |
| `MaxAge` | 10 min | Data becomes unavailable even to a subscriber. Reads cannot extend this limit. |

Only the first and last limits are set in the example. Zero `StaleTime` makes an ordinary result stale immediately. Nonpositive `GCTime`, `MaxAge` and `MaxEntries` disable their respective limits. An earlier snapshot already held by a caller remains unchanged.

## Absolute expiration

Inside a function returning `error`, pass its `ctx` and the first example's `client` to a loader returning a value and its absolute deadline. Replace the two sample fields with values from the same saved record.

```go
// In production, obtain both fields from the same persisted record.
savedValue := "restored"
savedExpiresAt := time.Now().Add(time.Minute)
load := func(context.Context) (string, time.Time, error) {
	return savedValue, savedExpiresAt, nil
}
value, err := soroi.FetchWithExpiry(
	ctx,
	client,
	"restored-value",
	load,
)
if err != nil {
	return err
}
_ = value
```

`FetchWithExpiry` keeps the source deadline authoritative. Restoring a record with ten seconds remaining should give it ten seconds of freshness. A future expiry can also retain a fallback value and error. Use [prefetching](query-options.en-US.md) when the only goal is to load early.

## Cache cleanup and resource release

| Operation | What remains |
| --- | --- |
| `client.Cancel(key)` | Stops the active load. Retained data and subscriptions remain. |
| `client.Remove(key)` | Discards this key’s result. Existing subscriptions can receive future values. |
| `client.Clear()` | Drops cached data across the client. The client stays usable. |
| `client.Close()` | Ends the client lifetime and releases its subscriptions. |

Use comparable keys that include the tenant and every input that changes the result. `Get` returns false on a type mismatch. Inspect `GetState[V](client, key).Err` for `ErrTypeMismatch`. Reuse the original type or choose another key.

[Transform a cached value](updates.en-US.md) · [Refresh a stale value](invalidation.en-US.md)
