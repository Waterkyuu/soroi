# Query tags and related invalidation

[简体中文](query-tags.zh-CN.md)

Alice belongs to tenant 42. Changing her name should refresh her profile and the tenant directory. Tenant 99 has a user with the same ID. That user must remain Carol.

## Query keys and tag scope

Query keys identify individual resources. Tags group queries that need to refresh together within a tenant.

```go
// User is the user data returned by detail and list queries.
type User struct {
	// Name contains the user's display name.
	Name string
}
```

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
defer client.Close()
ctx := context.Background()
var backend atomic.Value
backend.Store(User{Name: "Alice"})
tags := []string{"tenant:42:users"}
```

The sample source stores one immutable profile. Put the tenant in the keys themselves. A tag is a label for later operations and cannot isolate tenants that accidentally use the same key.

## Tag assignment across query types

The detail and list definitions use distinct keys and share the tag `tenant:42:users`.

```go
detailDefinition, err := soroi.QueryDefinition("tenant:42:user:7", func(context.Context) (User, error) {
	return backend.Load().(User), nil
})
if err != nil {
	panic(err)
}
detailDefinition.Tags = tags
listDefinition, err := soroi.QueryDefinition("tenant:42:users", func(context.Context) ([]User, error) {
	return []User{backend.Load().(User)}, nil
})
if err != nil {
	panic(err)
}
listDefinition.Tags = tags
```

The detail returns `User`. The list returns `[]User`. The two `Definition.Tags` fields use the same label. Register the definitions by using them with a client. Constructing a definition alone does not register a key.

## Tenant isolation and tag registration

Tenant 99 also has a user with ID 7. Give this query a separate tag to verify the refresh scope.

```go
otherDefinition, err := soroi.QueryDefinition("tenant:99:user:7", func(context.Context) (User, error) {
	return User{Name: "Carol"}, nil
})
if err != nil {
	panic(err)
}
otherDefinition.Tags = []string{"tenant:99:users"}
```

```go
if err := detailDefinition.Prefetch(ctx, client); err != nil {
	panic(err)
}
if err := listDefinition.Prefetch(ctx, client); err != nil {
	panic(err)
}
if err := otherDefinition.Prefetch(ctx, client); err != nil {
	panic(err)
}
detail := detailDefinition.Query(client)
list := listDefinition.Query(client)
defer detail.Close()
defer list.Close()
```

All three values are warm. Only the two views from tenant 42 are open. Prefetching also registers tags, so a cached entry can be selected without an open view.

## Refresh and removal by tag

After saving Bob, refresh by the tag for tenant 42. Check both subscriptions and the cached value for tenant 99.

```go
backend.Store(User{Name: "Bob"})
filter := soroi.QueryFilter{Tags: []string{"tenant:42:users"}}
results, err := client.InvalidateAndWait(ctx, filter)
if err != nil {
	panic(err)
}
fmt.Println("refreshed:", len(results))
fmt.Println("detail:", detail.Snapshot().Data.Name)
fmt.Println("list:", list.Snapshot().Data[0].Name)
otherUser, ok := soroi.Get[User](client, otherDefinition.Key)
if !ok {
	panic("missing other tenant")
}
fmt.Println("other tenant:", otherUser.Name)
```

`QueryFilter.Tags` selects both keys. `InvalidateAndWait` waits for the enabled subscriptions. Reuse the same filter to remove both cached results on sign-out.

```go
if err := client.Remove(filter); err != nil {
	panic(err)
}
fmt.Println("selected removed:", !detail.Snapshot().HasData && !list.Snapshot().HasData)
```

```text
refreshed: 2
detail: Bob
list: Bob
other tenant: Carol
selected removed: true
```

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

// User is the user data returned by detail and list queries.
type User struct {
	// Name contains the user's display name.
	Name string
}

// main refreshes tagged detail and list queries without touching another tenant's data.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
	defer client.Close()
	ctx := context.Background()
	var backend atomic.Value
	backend.Store(User{Name: "Alice"})
	tags := []string{"tenant:42:users"}

	detailDefinition, err := soroi.QueryDefinition("tenant:42:user:7", func(context.Context) (User, error) {
		return backend.Load().(User), nil
	})
	if err != nil {
		panic(err)
	}
	detailDefinition.Tags = tags
	listDefinition, err := soroi.QueryDefinition("tenant:42:users", func(context.Context) ([]User, error) {
		return []User{backend.Load().(User)}, nil
	})
	if err != nil {
		panic(err)
	}
	listDefinition.Tags = tags
	otherDefinition, err := soroi.QueryDefinition("tenant:99:user:7", func(context.Context) (User, error) {
		return User{Name: "Carol"}, nil
	})
	if err != nil {
		panic(err)
	}
	otherDefinition.Tags = []string{"tenant:99:users"}
	if err := detailDefinition.Prefetch(ctx, client); err != nil {
		panic(err)
	}
	if err := listDefinition.Prefetch(ctx, client); err != nil {
		panic(err)
	}
	if err := otherDefinition.Prefetch(ctx, client); err != nil {
		panic(err)
	}
	detail := detailDefinition.Query(client)
	list := listDefinition.Query(client)
	defer detail.Close()
	defer list.Close()

	backend.Store(User{Name: "Bob"})
	filter := soroi.QueryFilter{Tags: []string{"tenant:42:users"}}
	results, err := client.InvalidateAndWait(ctx, filter)
	if err != nil {
		panic(err)
	}
	fmt.Println("refreshed:", len(results))
	fmt.Println("detail:", detail.Snapshot().Data.Name)
	fmt.Println("list:", list.Snapshot().Data[0].Name)
	otherUser, ok := soroi.Get[User](client, otherDefinition.Key)
	if !ok {
		panic("missing other tenant")
	}
	fmt.Println("other tenant:", otherUser.Name)

	if err := client.Remove(filter); err != nil {
		panic(err)
	}
	fmt.Println("selected removed:", !detail.Snapshot().HasData && !list.Snapshot().HasData)
}
```

</details>

## Tag retention

Opening another view of the same key can add labels. Closing that view alone does not undo registration. `Set` and `Update` preserve existing labels. For a request that must stop, use `Cancel`. To drop data, use `Remove`.

## Tag matching rules

- Multiple requested tags use OR: `Tags: []string{"users", "orders"}` selects queries containing `"users"` or `"orders"`.
- `Keys`, `Tags`, and `Predicate` use AND. A key must satisfy every configured restriction.
- Tags use exact, case-sensitive string matching without prefix matching or whitespace normalization. An empty string is an ordinary tag value.
- A query is processed once even if it has several matching labels or the filter repeats a label.
- Explicit `Keys` determine first-occurrence result order; order is unspecified without a key list.

This local fragment can be placed inside an application function. It restricts selection to two keys with either requested tag, then excludes the detail key:

```go
filter := soroi.QueryFilter{
    Keys: []any{"tenant:42:user:7", "tenant:42:users"},
    Tags: []string{"tenant:42:users", "tenant:42:orders"},
    Predicate: func(key any) bool {
        return key != "tenant:42:user:7"
    },
}
```

Only registered queries still retained by the Client participate. Unused definitions, missing keys, and queries without a requested label are excluded. Predicates receive only candidates already satisfying key and tag restrictions. Other [query selection rules](query-filters.en-US.md) remain unchanged.

## Tag merging and lifecycle for a shared key

When several definitions or consumers use the same key, registered labels are combined rather than replaced by the latest call. Closing a handle does not unregister its labels. Reading the same key through an entry point without tags also preserves them.

| State transition | Tag behavior |
| --- | --- |
| Load completion or failure, invalidation, cancellation, `Set`, or `Update` | Preserve registered labels |
| Data removal or eviction while subscriptions or query state remain | Retain labels with the remaining query state |
| Complete removal of an unsubscribed key by `Remove`, `Clear`, capacity eviction, or GC | Release its labels |
| Client closure | Release all labels owned by that Client |

Reaching `MaxAge` makes data unavailable but does not necessarily remove the entire query state. Label retention follows the existing state-cleanup rules.

Declaring new labels adds relationships without deleting previous labels. To replace a key's label set, close all subscriptions for that key, call `Remove(key)` to release its old state, then use the new definition. See [cache and lifecycle](cache.en-US.md) for retention policies.

## Tag validation and concurrency safety

Invalid keys, result-type conflicts, a nil Fetcher that cannot satisfy the operation, and contexts canceled before invocation do not register tags. Backend failures or wait cancellation after registration do not roll it back.

Selection reads registered labels under the Client lock; application predicates run outside it. Tag matching uses query state at the start of selection. Labels added during predicate evaluation do not expand that operation's selected keys. Selection and backend writes are not a transaction.

Applications must synchronize concurrent changes to definition slices and data captured by predicates. Query keys must still include parameters and identity scope affecting results. When tenants share a Client, use scoped labels such as `"tenant:42:users"` or combine tags with key predicates to restrict targets.

[Combine keys, labels and predicates](query-filters.en-US.md) · [Notify another process](shared-invalidation.en-US.md)
