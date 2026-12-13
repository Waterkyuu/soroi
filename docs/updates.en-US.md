# Atomic cache updates

[简体中文](updates.zh-CN.md)

A profile save returns Bob. An open list still shows Alice. Patch row 42 while preserving the snapshot the UI is already rendering.

## Initial data and cache snapshots

Capture the current list with `GetState` before applying the update.

```go
// User contains the fields displayed in a user list.
type User struct {
	// ID identifies the user within the list.
	ID int
	// Name contains the user's display name.
	Name string
}
```

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
if err := soroi.Set(client, "users", []User{{ID: 42, Name: "Alice"}}); err != nil {
	panic(err)
}
before := soroi.GetState[[]User](client, "users")
```

`before` holds the original slice. Copying the snapshot only copies its slice descriptor. Writing to `before.Data[0]` would change what other readers see.

## Immutable updates

The `Update` callback copies the list and modifies user 42 in the copy.

```go
err := soroi.Update(client, "users", func(users []User) ([]User, error) {
	next := slices.Clone(users)
	for i := range next {
		if next[i].ID == 42 {
			next[i].Name = "Bob"
		}
	}
	return next, nil
})
if err != nil {
	panic(err)
}
```

`slices.Clone` is sufficient because this row contains an integer and a string. Copy any nested map, slice or pointed-to object you intend to edit. The callback is invoked once when data is available and runs outside the cache lock. Keep external writes outside it.

## Update results and snapshot isolation

Read the same key again and compare the names in the original and current snapshots.

```go
after := soroi.GetState[[]User](client, "users")
fmt.Println("before:", before.Data[0].Name)
fmt.Println("after:", after.Data[0].Name)
```

```text
before: Alice
after: Bob
```

<details>
<summary>Complete example · main.go</summary>

```go
package main

import (
	"fmt"
	"slices"
	"time"

	"github.com/Waterkyuu/soroi"
)

// User contains the fields displayed in a user list.
type User struct {
	// ID identifies the user within the list.
	ID int
	// Name contains the user's display name.
	Name string
}

// main updates one cached list item while preserving previously read data.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	if err := soroi.Set(client, "users", []User{{ID: 42, Name: "Alice"}}); err != nil {
		panic(err)
	}
	before := soroi.GetState[[]User](client, "users")

	err := soroi.Update(client, "users", func(users []User) ([]User, error) {
		next := slices.Clone(users)
		for i := range next {
			if next[i].ID == 42 {
				next[i].Name = "Bob"
			}
		}
		return next, nil
	})
	if err != nil {
		panic(err)
	}
	after := soroi.GetState[[]User](client, "users")
	fmt.Println("before:", before.Data[0].Name)
	fmt.Println("after:", after.Data[0].Name)
}
```

</details>

## Concurrent write conflicts

Suppose the callback reads Alice, a push stores Carol, and the callback returns Bob. `Update` returns `ErrUpdateConflict`. Carol remains visible. Read the new state before deciding whether the original edit still makes sense. A failed callback also leaves the cached value untouched.

| What you know | Choose |
| --- | --- |
| The entire authoritative result | `Set` publishes it and supersedes older loads. |
| A change to a known row | `Update` commits only if the same key is unchanged. |
| The edit may change sorting, membership or totals | [Invalidate the list](invalidation.en-US.md) so the source recomputes it. |

## Error handling

| Condition | Error |
| --- | --- |
| Missing data or data beyond `MaxAge` | `ErrNoData` |
| Same-key state changes while the callback computes | `ErrUpdateConflict` |
| Nil callback | `ErrNoUpdater` |
| Invalid query key | `ErrInvalidKey` |
| Callback data type differs from the key's existing type | `ErrTypeMismatch` |
| Client closed, including during the callback | `ErrClosed` |
| Application callback fails | Original callback error |

Use `errors.Is` to inspect library errors. Missing data, validation failures, and an already-closed Client prevent the callback from running. Closing the Client after a callback starts prevents its result from being written.

## Query state and diagnostic events

After success, `Get` reads the new data and existing `Query` handles receive a new state through `Updates()`. Previously returned snapshots are not replaced; shared data must still be treated as immutable.

A successful update emits `EventLocalWrite` with `ReasonSet`. A conflict emits no successful write event. See [diagnostic events](events.en-US.md) for event fields.

[Connect the edit to a write](mutations.en-US.md)
