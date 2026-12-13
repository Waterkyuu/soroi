# Mutations and cache synchronization

[简体中文](mutations.zh-CN.md)

A user changes Alice to Bob. The write returns the updated profile. The list is sorted on the server, so only the server knows where Bob belongs.

## List queries and subscriptions

When the user opens the list, the view subscribes with `Query`. The same subscription receives the refreshed list after the name change.

```go
// User contains the profile returned by the backend.
type User struct {
	// Name contains the user's display name.
	Name string
}
```

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
ctx := context.Background()

var backend atomic.Value
backend.Store(User{Name: "Alice"})
getUsers := func(context.Context) ([]User, error) {
	return []User{backend.Load().(User)}, nil
}
users := soroi.Query(client, "users", getUsers)
defer users.Close()
before, err := soroi.Fetch(ctx, client, "users", getUsers)
if err != nil {
	panic(err)
}
fmt.Println("before:", before[0].Name)
```

`backend` is the sample database. `users` keeps the list observed. `Fetch` waits for its first result so the example starts with Alice already on screen.

## Mutation functions and success callbacks

The mutation function saves the new name. After the write succeeds, `onSuccess` updates the profile and requests the latest list.

```go
rename := soroi.Mutation(client, func(ctx context.Context, name string) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, err
	}
	user := User{Name: name}
	backend.Store(user)
	return user, nil
}, func(ctx context.Context, user User, _ string) error {
	updateErr := soroi.Set(client, "user:42", user)
	_, refreshErr := client.InvalidateAndWait(ctx, "users")
	return errors.Join(updateErr, refreshErr)
})
defer rename.Close()
```

The first function commits one write. The second is `onSuccess`. It receives the returned `User` and original input, writes the known detail with `Set`, then waits for the observed list to reload. Constructing `Mutation` runs neither function.

## Mutation and synchronization errors

After calling `Mutate`, check the write and cache synchronization results separately before deciding which operation to retry.

```go
result, err := rename.Mutate(ctx, "Bob")
if err != nil {
	panic(err)
}
if result.SyncErr != nil {
	panic(result.SyncErr)
}
```

The first error belongs to the write. `result.SyncErr` means the write succeeded but some cache work failed. The example stops on either error. In a UI, show a successful save and retry the failed refresh separately when only `SyncErr` is set. Repeating a payment or creating another record here could duplicate the business operation.

```go
after := users.Snapshot().Data
detailValue, ok := soroi.Get[User](client, "user:42")
if !ok {
	panic("missing user detail")
}
fmt.Println("detail:", detailValue.Name)
fmt.Println("list:", after[0].Name)
```

```text
before: Alice
detail: Bob
list: Bob
```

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

// User contains the profile returned by the backend.
type User struct {
	// Name contains the user's display name.
	Name string
}

// main synchronizes a detail cache and an observed list after changing a user.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	ctx := context.Background()

	var backend atomic.Value
	backend.Store(User{Name: "Alice"})
	getUsers := func(context.Context) ([]User, error) {
		return []User{backend.Load().(User)}, nil
	}
	users := soroi.Query(client, "users", getUsers)
	defer users.Close()
	before, err := soroi.Fetch(ctx, client, "users", getUsers)
	if err != nil {
		panic(err)
	}
	fmt.Println("before:", before[0].Name)

	rename := soroi.Mutation(client, func(ctx context.Context, name string) (User, error) {
		if err := ctx.Err(); err != nil {
			return User{}, err
		}
		user := User{Name: name}
		backend.Store(user)
		return user, nil
	}, func(ctx context.Context, user User, _ string) error {
		updateErr := soroi.Set(client, "user:42", user)
		_, refreshErr := client.InvalidateAndWait(ctx, "users")
		return errors.Join(updateErr, refreshErr)
	})
	defer rename.Close()
	result, err := rename.Mutate(ctx, "Bob")
	if err != nil {
		panic(err)
	}
	if result.SyncErr != nil {
		panic(result.SyncErr)
	}

	after := users.Snapshot().Data
	detailValue, ok := soroi.Get[User](client, "user:42")
	if !ok {
		panic("missing user detail")
	}
	fmt.Println("detail:", detailValue.Name)
	fmt.Println("list:", after[0].Name)
}
```

</details>

## Mutation state and concurrency limits

The view can disable the save button while the mutation is `Pending`, including during synchronization.

Read `rename.Snapshot()` for the initial render and receive later states from `rename.Updates()`. Pending covers synchronization too. An overlapping call on this handle returns `ErrMutationBusy`. Separate handles still need application-level write protection.

Here `rename` is a `MutationHandle[string, User]`. The caller receives a `MutationResult[User]` for that save. Other views can observe the same handle's latest `MutationSnapshot[User]`. Pass `nil` as the third argument to `Mutation` if no cache work is needed.

## Mutation options

| `MutationOptions` field | Default | Purpose |
| --- | --- | --- |
| `Executor` | nil, inherits Client configuration | Limit concurrent and queued write callbacks |

The former `MutationOptions[I, V].OnSuccess` field is replaced by the third `Mutation` argument. Remove type arguments from `MutationOptions` and pass the success callback separately. The compiler rejects callbacks whose result or input types do not match the write function.

Execution options are optional and limited to one value. Extra values produce a failed handle with `ErrTooManyOptions` in `Snapshot().Err`, the initial `Updates()` state, and subsequent `Mutate` calls; neither callback runs. Options are copied, but captured application data still needs synchronization. Cache keys and invalidation predicates should include tenant and user scope that affects results.

An [execution budget](execution.en-US.md) holds capacity only during the business write, releasing it before cache synchronization. Client query retry and timeout settings do not apply to Mutation. Set write deadlines through the context passed to `Mutate`.

## Cancellation and closure

Caller cancellation, `rename.Close()`, or Client closure cancels the write context. Business callbacks must honor cancellation; `Close()` does not wait for callbacks that ignore it.

Explicit handle closure immediately closes `Updates()` and is idempotent. Client closure also closes its Mutation update channels asynchronously. `Mutate` may continue waiting until the business callback finishes.

Cancellation does not prove a remote write was rolled back. If the callback returns success after cancellation, soroi still synchronizes the cache and retains the successful result. Closed handles send no further notifications, but `Snapshot()` records the eventual result. A closed Client can cause a separate `SyncErr` during synchronization.

## Error handling

| Condition | Error or outcome |
| --- | --- |
| Nil business callback | `ErrNoMutator` |
| Same handle already executing | `ErrMutationBusy` |
| Closed handle | `ErrMutationClosed` |
| Closed Client | `ErrClosed` |
| Full execution and queue capacity | `ErrQueueFull`, without invoking the business callback |
| Context canceled before starting | Context error, without invoking the business callback |
| Business callback error | Reported through the returned `error` and snapshot `Err` |
| Cache synchronization fails after write success | Reported through result and snapshot `SyncErr` |

Construction errors are exposed through `Snapshot().Err`, the initial `Updates()` state, and subsequent `Mutate` calls. This feature provides no multi-key transaction, backend rollback, or automatic idempotency handling.

[Refresh several views with a tag](query-tags.en-US.md) · [Inspect per-key results](invalidation.en-US.md)
