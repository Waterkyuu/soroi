# Query filters and bulk operations

[简体中文](query-filters.zh-CN.md)

A user signs out of tenant 42. Clear its profile and directory while keeping tenant 99’s profile warm. The two profiles use the same resource name.

## Query keys and tenant isolation

Both tenants have profiles. A struct key containing the tenant ID and resource name keeps their entries separate.

```go
// ResourceKey identifies a resource within a tenant.
type ResourceKey struct {
	// TenantID separates data belonging to different tenants.
	TenantID int
	// Resource identifies the kind of query result.
	Resource string
}
```

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
defer client.Close()

detailKey := ResourceKey{TenantID: 42, Resource: "profile"}
listKey := ResourceKey{TenantID: 42, Resource: "users"}
otherKey := ResourceKey{TenantID: 99, Resource: "profile"}
if err := soroi.Set(client, detailKey, "Alice"); err != nil {
	panic(err)
}
if err := soroi.Set(client, listKey, []string{"Alice"}); err != nil {
	panic(err)
}
if err := soroi.Set(client, otherKey, "Carol"); err != nil {
	panic(err)
}
```

Every field is comparable. The tenant determines who owns the data, the resource determines what it represents. The list and detail can have different result types.

## Custom filter predicates

The predicate matches only `ResourceKey` values belonging to tenant 42.

```go
filter := soroi.QueryFilter{
	Predicate: func(key any) bool {
		resource, ok := key.(ResourceKey)
		return ok && resource.TenantID == 42
	},
}
```

`Predicate` receives `any`. The checked assertion leaves unrelated string keys alone. A zero `QueryFilter{}` selects **all existing queries**. Use a non-nil empty `Keys` slice to select none.

## Bulk invalidation and removal

Invalidate and then remove the same set of entries. Compare the snapshots after each operation.

```go
if err := client.Invalidate(filter, soroi.InvalidateOptions{
	Refetch: soroi.RefetchNone,
}); err != nil {
	panic(err)
}
fmt.Println("detail stale:", soroi.GetState[string](client, detailKey).Stale)
fmt.Println("list stale:", soroi.GetState[[]string](client, listKey).Stale)
fmt.Println("other tenant stale:", soroi.GetState[string](client, otherKey).Stale)
```

`RefetchNone` prevents new work. The old values are still readable. Now discard the selected entries. Each operation evaluates the filter again.

```go
if err := client.Remove(filter); err != nil {
	panic(err)
}
fmt.Println("detail retained:", soroi.GetState[string](client, detailKey).HasData)
fmt.Println("list retained:", soroi.GetState[[]string](client, listKey).HasData)
fmt.Println("other tenant data:", soroi.GetState[string](client, otherKey).Data)
```

```text
detail stale: true
list stale: true
other tenant stale: false
detail retained: false
list retained: false
other tenant data: Carol
```

<details>
<summary>Complete example · main.go</summary>

```go
package main

import (
	"fmt"
	"time"

	"github.com/Waterkyuu/soroi"
)

// ResourceKey identifies a resource within a tenant.
type ResourceKey struct {
	// TenantID separates data belonging to different tenants.
	TenantID int
	// Resource identifies the kind of query result.
	Resource string
}

// main invalidates and removes tenant 42's cached results without affecting tenant 99.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
	defer client.Close()

	detailKey := ResourceKey{TenantID: 42, Resource: "profile"}
	listKey := ResourceKey{TenantID: 42, Resource: "users"}
	otherKey := ResourceKey{TenantID: 99, Resource: "profile"}
	if err := soroi.Set(client, detailKey, "Alice"); err != nil {
		panic(err)
	}
	if err := soroi.Set(client, listKey, []string{"Alice"}); err != nil {
		panic(err)
	}
	if err := soroi.Set(client, otherKey, "Carol"); err != nil {
		panic(err)
	}

	filter := soroi.QueryFilter{
		Predicate: func(key any) bool {
			resource, ok := key.(ResourceKey)
			return ok && resource.TenantID == 42
		},
	}
	if err := client.Invalidate(filter, soroi.InvalidateOptions{
		Refetch: soroi.RefetchNone,
	}); err != nil {
		panic(err)
	}
	fmt.Println("detail stale:", soroi.GetState[string](client, detailKey).Stale)
	fmt.Println("list stale:", soroi.GetState[[]string](client, listKey).Stale)
	fmt.Println("other tenant stale:", soroi.GetState[string](client, otherKey).Stale)

	if err := client.Remove(filter); err != nil {
		panic(err)
	}
	fmt.Println("detail retained:", soroi.GetState[string](client, detailKey).HasData)
	fmt.Println("list retained:", soroi.GetState[[]string](client, listKey).HasData)
	fmt.Println("other tenant data:", soroi.GetState[string](client, otherKey).Data)
}
```

</details>

## Filter composition

`Keys`, `Tags` and `Predicate` must all match when supplied. Inside `Tags`, one matching tag is enough. For example, add `Keys: []any{detailKey, otherKey}` to the filter above. Only tenant 42’s profile now qualifies.

| Field | Type | Default | Contract |
| --- | --- | --- | --- |
| `Keys` | `[]any` | nil | Restrict candidate keys; nil is unrestricted, while a non-nil empty slice selects nothing |
| `Tags` | `[]string` | nil | Require any matching registered label; nil is unrestricted, while a non-nil empty slice selects nothing |
| `Predicate` | `func(key any) bool` | nil | Further restrict candidates; nil accepts all candidates |

| Filter value | Selected queries |
| --- | --- |
| `soroi.QueryFilter{}` | All existing queries |
| `soroi.QueryFilter{Keys: nil}` | All existing queries |
| `soroi.QueryFilter{Keys: []any{}}` | No queries |
| `soroi.QueryFilter{Keys: []any{"users"}}` | The existing `"users"` query |
| `soroi.QueryFilter{Predicate: func(key any) bool { return key == "users" }}` | The existing `"users"` query |

## Bulk operations and return values

| Method | Return value | Effect on selected queries |
| --- | --- | --- |
| `client.Invalidate(target, options...)` | `error` | Retain data, mark it stale, and schedule refreshes according to options; return without awaiting refresh completion |
| `client.InvalidateAndWait(ctx, target, options...)` | `([]RefreshResult, error)` | Mark data stale and await the refresh outcomes associated with this invalidation |
| `client.Cancel(target)` | `error` | Cancel active shared loads while retaining completed data and subscriptions |
| `client.Remove(target)` | `error` | Cancel active shared loads, clear cached data, errors, and associated cleanup timers, and retain subscriptions |

The selection itself never creates missing queries. A predicate sees a snapshot of candidates and runs outside the lock. A key created after selection begins may require a later pass. Close old views before switching accounts so they cannot request data again.

## Errors and context cancellation

`InvalidateAndWait` requires a non-nil `context.Context` as `ctx`.

| Condition | Returned behavior |
| --- | --- |
| Nil target, non-comparable key, or an invalid key within a key list | `ErrInvalidKey`; no partial operation-owned changes or predicate calls |
| A nil `func(any) bool` passed directly | `ErrInvalidKey` |
| A nil `QueryFilter.Predicate` field | Valid; no predicate restriction |
| Client closed before invocation | `ErrClosed`; the predicate is not evaluated |
| Client closed during predicate evaluation | `ErrClosed` before applying the operation |
| `InvalidateAndWait` context canceled before invocation | Context error; no selection or invalidation |
| Context canceled while awaiting refreshes | End this call's unfinished waits; Client-owned refreshes continue |

Call `Cancel` or `Remove` explicitly to stop the actual refreshes. See [invalidation and refresh](invalidation.en-US.md) for per-key refresh errors and execution-budget errors from `InvalidateAndWait`.

[Group different keys by tag](query-tags.en-US.md) · [Wait for a refresh](invalidation.en-US.md)
