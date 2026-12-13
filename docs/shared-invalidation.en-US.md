# Cross-instance invalidation and shared tags

[简体中文](shared-invalidation.zh-CN.md)

A saves Bob. B still displays Alice in a profile and a directory. Instead of waiting a minute, send one tenant-scoped invalidation and let B decide when to refresh.

## Redis notification and tag settings

Use the [two-client cache setup](shared-cache.en-US.md#example-setup) with Pub/Sub enabled on the disposable Redis instance. Set `REDIS_ADDR=127.0.0.1:16379` to run this standalone example against the same instance. The program defaults to `127.0.0.1:6379` when the variable is unset. It resets the demo tag in the `soroi-invalidation-demo` namespace before the first read.

Inside the example’s `run() error`, `remote` is the application’s Redis connection. Enable notification delivery and tag storage separately. Both instances need the same namespace and layout.

```go
store, err := redistore.New(
	remote,
	redistore.Options{Prefix: "soroi-invalidation-demo", EnableTags: true, EnableNotifications: true},
)
if err != nil {
	return err
}
```

## Shared records and tag assignment

The profile and list use separate records linked by a shared tag.

```go
detailShared, err := soroi.NewSharedCache(store, soroi.SharedCacheOptions[User]{
	Key: "tenant:42:user:7:v1", Format: "user.json.v1", TTL: 5 * time.Minute, ShareTags: true,
})
if err != nil {
	return err
}
listShared, err := soroi.NewSharedCache(store, soroi.SharedCacheOptions[[]User]{
	Key: "tenant:42:users:v1", Format: "users.json.v1", TTL: 5 * time.Minute, ShareTags: true,
})
if err != nil {
	return err
}
tags := []string{"tenant:42:users"}
```

`ShareTags` opts each record into remote registration. The two records have distinct keys and formats. Both use `tenant:42:users`. After resetting the test label, bind each definition to its cache. The disabled handles make it possible to see the stale state before a new read.

```go
var source atomic.Value
source.Store(User{Name: "Alice"})
var calls atomic.Int64
detail, err := soroi.QueryDefinition(
	"detail",
	func(context.Context) (User, error) { calls.Add(1); return source.Load().(User), nil },
	soroi.QueryOptions{Disable: true},
)
if err != nil {
	return err
}
detail.Tags = tags
detail.Shared = detailShared
list, err := soroi.QueryDefinition(
	"list",
	func(context.Context) ([]User, error) { calls.Add(1); return []User{source.Load().(User)}, nil },
	soroi.QueryOptions{Disable: true},
)
if err != nil {
	return err
}
list.Tags = tags
list.Shared = listShared
```

## Invalidation subscriptions and cache warming

Both instances establish their subscriptions before warming the cache so they can receive invalidations during warmup.

```go
a := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
b := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer a.Close()
defer b.Close()
watchA, err := a.WatchShared(ctx, store, soroi.InvalidateOptions{Refetch: soroi.RefetchNone})
if err != nil {
	return err
}
defer watchA.Close()
watchB, err := b.WatchShared(ctx, store, soroi.InvalidateOptions{Refetch: soroi.RefetchNone})
if err != nil {
	return err
}
defer watchB.Close()
```

One `WatchShared` per client and store covers both keys. `RefetchNone` lets the watcher mark data stale while retaining the old value. A prefetches both records. B reads them and opens two views.

```go
if err := detail.Prefetch(ctx, a); err != nil {
	return err
}
if err := list.Prefetch(ctx, a); err != nil {
	return err
}
if _, err := detail.Fetch(ctx, b); err != nil {
	return err
}
if _, err := list.Fetch(ctx, b); err != nil {
	return err
}
d, l := detail.Query(b), list.Query(b)
defer d.Close()
defer l.Close()
```

## Committed writes and tag invalidation

A commits the name change before calling `InvalidateSharedTags` so B can read the committed value when it refreshes.

```go
source.Store(User{Name: "Bob"})
if err := a.InvalidateSharedTags(
	ctx,
	store,
	tags,
	soroi.InvalidateOptions{Refetch: soroi.RefetchNone},
); err != nil {
	return err
}
if err := waitStale(ctx, d); err != nil {
	return err
}
if err := waitStale(ctx, l); err != nil {
	return err
}
```

The complete example waits for both `Updates()` channels, then explicitly fetches each result. The two new source calls belong to two different keys. Acknowledgement from Redis does not mean all peers have consumed the event.

```text
initial detail: Alice
initial list: Alice
source calls: 2
notified detail stale: true
notified list stale: true
retained detail: Alice
refreshed detail: Bob
refreshed list: Bob
source calls: 4
```

<details>
<summary>Complete example · main.go</summary>

```go
// Command shared_invalidation demonstrates typed remote tag invalidation and local notification delivery.
package main

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
	redistore "github.com/Waterkyuu/soroi/store/redis"
	"github.com/redis/go-redis/v9"
)

// User represents the immutable source value shared by detail and list queries.
type User struct {
	// Name is the display name returned by the authoritative source.
	Name string
}

// main reports configuration and query errors to the shell.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run commits a simulated source change before remotely invalidating two related query result types.
func run() error {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	remote := redis.NewClient(&redis.Options{
		Addr: addr, ContextTimeoutEnabled: true, DialTimeout: time.Second,
		ReadTimeout: time.Second, WriteTimeout: time.Second, MaxRetries: -1,
	})
	defer func() { _ = remote.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := remote.Ping(ctx).Err(); err != nil {
		return err
	}
	store, err := redistore.New(
		remote,
		redistore.Options{Prefix: "soroi-invalidation-demo", EnableTags: true, EnableNotifications: true},
	)
	if err != nil {
		return err
	}
	detailShared, err := soroi.NewSharedCache(store, soroi.SharedCacheOptions[User]{
		Key: "tenant:42:user:7:v1", Format: "user.json.v1", TTL: 5 * time.Minute, ShareTags: true,
	})
	if err != nil {
		return err
	}
	listShared, err := soroi.NewSharedCache(store, soroi.SharedCacheOptions[[]User]{
		Key: "tenant:42:users:v1", Format: "users.json.v1", TTL: 5 * time.Minute, ShareTags: true,
	})
	if err != nil {
		return err
	}
	tags := []string{"tenant:42:users"}
	// Reset only the reserved demonstration namespace's label so repeated runs produce the same output.
	if _, err := store.InvalidateTags(ctx, tags); err != nil {
		return err
	}
	var source atomic.Value
	source.Store(User{Name: "Alice"})
	var calls atomic.Int64
	detail, err := soroi.QueryDefinition(
		"detail",
		func(context.Context) (User, error) { calls.Add(1); return source.Load().(User), nil },
		soroi.QueryOptions{Disable: true},
	)
	if err != nil {
		return err
	}
	detail.Tags = tags
	detail.Shared = detailShared
	list, err := soroi.QueryDefinition(
		"list",
		func(context.Context) ([]User, error) { calls.Add(1); return []User{source.Load().(User)}, nil },
		soroi.QueryOptions{Disable: true},
	)
	if err != nil {
		return err
	}
	list.Tags = tags
	list.Shared = listShared
	a := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	b := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer a.Close()
	defer b.Close()
	watchA, err := a.WatchShared(ctx, store, soroi.InvalidateOptions{Refetch: soroi.RefetchNone})
	if err != nil {
		return err
	}
	defer watchA.Close()
	watchB, err := b.WatchShared(ctx, store, soroi.InvalidateOptions{Refetch: soroi.RefetchNone})
	if err != nil {
		return err
	}
	defer watchB.Close()
	if err := detail.Prefetch(ctx, a); err != nil {
		return err
	}
	if err := list.Prefetch(ctx, a); err != nil {
		return err
	}
	if _, err := detail.Fetch(ctx, b); err != nil {
		return err
	}
	if _, err := list.Fetch(ctx, b); err != nil {
		return err
	}
	d, l := detail.Query(b), list.Query(b)
	defer d.Close()
	defer l.Close()
	fmt.Printf("initial detail: %s\n", d.Snapshot().Data.Name)
	fmt.Printf("initial list: %s\n", l.Snapshot().Data[0].Name)
	fmt.Printf("source calls: %d\n", calls.Load())
	// In production, this step is a successful database or API commit.
	source.Store(User{Name: "Bob"})
	if err := a.InvalidateSharedTags(
		ctx,
		store,
		tags,
		soroi.InvalidateOptions{Refetch: soroi.RefetchNone},
	); err != nil {
		return err
	}
	if err := waitStale(ctx, d); err != nil {
		return err
	}
	if err := waitStale(ctx, l); err != nil {
		return err
	}
	fmt.Printf("notified detail stale: %t\n", d.Snapshot().Stale)
	fmt.Printf("notified list stale: %t\n", l.Snapshot().Stale)
	fmt.Printf("retained detail: %s\n", d.Snapshot().Data.Name)
	newDetail, err := detail.Fetch(ctx, b)
	if err != nil {
		return err
	}
	newList, err := list.Fetch(ctx, b)
	if err != nil {
		return err
	}
	fmt.Printf("refreshed detail: %s\n", newDetail.Name)
	fmt.Printf("refreshed list: %s\n", newList[0].Name)
	fmt.Printf("source calls: %d\n", calls.Load())
	return nil
}

// waitStale waits for notification publication without sleeps, polling, or assumptions about delivery latency.
func waitStale[V any](ctx context.Context, query *soroi.QueryHandle[V]) error {
	for {
		select {
		case state := <-query.Updates():
			if state.HasData && state.Stale {
				return nil
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
```

</details>

## Notification recovery and watcher statistics

Pub/Sub has no replay. When a watcher reconnects, a scope reset marks potentially affected local entries stale. `Resyncs` counts these resets, `Errors` counts failures, and `LastError` can remain populated after recovery. A `RegisteredTags` message only adds tag membership. It leaves the value fresh.

| Watch statistic | Meaning |
| --- | --- |
| `Invalidations` | Number of matching local queries changed by normal remote operations; duplicate receipts and membership-only messages do not increase it |
| `Resyncs` | Startup and connection-gap resets, including resets with no retained queries |
| `Errors` | Transport, decoding, and unexpected stream-closure failures reported by the source |
| `LastError` | Latest diagnostic error, retained after recovery |

## API contracts

| API | Contract |
| --- | --- |
| `client.WatchShared(ctx, store, options...)` | Confirm subscription admission, mark existing bound queries stale, and return a `*SharedWatcher` with zero or one refresh policy |
| `watch.Close()` | Cancel processing and wait for watcher-owned subscription release; idempotent and safe under concurrent closure |
| `watch.Done()` | Close after processing stops and resources are released |
| `watch.Stats()` | Return `SharedWatchStats` with cumulative delivery and recovery statistics |
| `definition.InvalidateShared(ctx, client, options...)` | Commit remote key invalidation before applying the exact local-key invalidation; publish one operation receipt |
| `shared.Invalidate(ctx)` | Perform remote key invalidation only; active watchers can still invalidate their local queries asynchronously |
| `client.InvalidateSharedTags(ctx, store, tags, options...)` | Commit remote OR-matching tag invalidation, then apply it to this Client's bound queries; no remote rollback on local failure |
| `store.InvalidateTags(ctx, tags)` | Return the committed tag receipt without directly operating on a Client |

Use the same `Store` object for a Client's query configurations and its watcher. `InvalidationScope()` is a process-local routing identity, not a cross-process cache key. Different processes may create different Store objects with the same Redis address, Prefix, and EnableTags configuration; their notifications use the same remote channel. Different local Store objects intentionally have separate routing identities, even when their remote configurations happen to match.

Create one watcher per Client and Store pair. Key-only notifications work with the default Redis layout when EnableNotifications is true. A store with notifications disabled rejects WatchShared before subscribing; plain key invalidation needs no PUBLISH permission. `EnableTags` is required for remote tag operations; `ShareTags` requests remote registration from the query definition. Constructor validation returns `ErrSharedCapability` when the configured store cannot register tags. A custom RedisClient implementing only Eval can continue to provide shared storage, but WatchShared requires the optional Subscribe capability.

Notification transport supports a single Redis primary, Sentinel clients, and Redis Cluster. A go-redis Ring contains independent servers without cluster-wide Pub/Sub forwarding; enabling notifications with a Ring is rejected with ErrSharedCapability. A Ring can still store shared results.

Watch setup uses the caller context and Client lifetime. The Redis adapter bounds initial subscription acknowledgement by one second; command-client dial settings also apply. Tag invalidation uses the supplied caller context directly: give it a deadline suitable for the operation. Key invalidation retains SharedCacheOptions.Timeout. These explicit invalidation calls do not automatically retry business writes.

## Notification policy and local lifecycle

`WatchShared` accepts zero or one `InvalidateOptions` value. Omitted options and the zero value use `RefetchObserved` with `RefetchAfterLoad: false`: matching retained results become stale and enabled observers refresh when no load is active. Set `RefetchAfterLoad: true` to coalesce an active load into at most one follow-up. Extra configurations return `ErrTooManyOptions` before opening a subscription or marking local queries stale. `RefetchNone` publishes stale state without starting new work.

Notifications preserve HasData and existing values. They do not enable disabled handles or create subscriptions for unobserved queries. A subsequent explicit Fetch can load a replacement. Query handles still own their own Close, independently of watcher lifetime.

Bindings survive local Set, Update, data-age expiry, and data removal while a handle or active query state retains ownership. A completely released query key loses its binding and does not participate in later notifications. Local Set and Update still perform no remote write. Remove, Clear, GC, and Client.Close do not delete Redis records or publish remote invalidations.

Operation IDs suppress duplicate application of the most recent receipt. This covers a helper's local invalidation racing with its own broadcast. Receipts do not impose a business transaction order or promise exactly-once delivery across reconnects. Delayed older operations can conservatively cause another refresh.

Caller cancellation and Client.Close stop the watcher. Client.Close initiates cancellation; `watch.Close()` or waiting for Done provides the resource-release barrier. The borrowed Redis command client stays open. An unexpectedly closed stream triggers a final scope reset, records an error, and terminates the watcher; inspect Done and recreate it when using a custom source with a terminal failure.

## Remote tag registration and matching

Remote labels follow the local exact-string and OR rules: case-sensitive comparison, no prefix or whitespace normalization, duplicate labels have no additional effect, and an empty string is an ordinary tag. An empty invalidation list is a no-op. Tenant boundaries must be part of the label or Redis namespace, for example `tenant:42:users`.

Remote registration occurs during a shared read, including a shared hit. Constructing a definition, creating a disabled handle, or reusing a fresh local result does not perform Redis I/O and therefore does not register new remote relationships. Local labels remain available for QueryFilter operations. To register newly added remote labels immediately, start an explicit Refetch through a handle using the updated definition.

Remote membership is additive per shared key. A tagged store's Read checks all recorded labels, including labels registered by another Client. Other readers of that record inherit its remote membership even when their own ShareTags setting is false. RegisteredTags notifications transfer newly added relationships into retained local bindings without marking their data stale. This makes a later peer-declared tag invalidation reach the same shared key locally.

After learning remote dependencies, typed query reads confirm the version snapshot before reusing a tagged result. A changed snapshot discards the cached payload and falls back to the source. This closes the interval in which a notification could arrive before an unknown tag is registered locally. Tagged reuse adds a confirmation read; untagged records keep the original single-read path.

Per-key invalidation, data expiry, and local removal do not remove remote membership. Membership and tag generations persist within the namespace. Schema or grouping changes requiring a different membership set should use a new versioned shared key or namespace. No query predicate or local QueryFilter is serialized into a remote scan.

## Atomic versions and Redis Cluster layout

With EnableTags false, each record retains its per-key hash slot. With EnableTags true, every record and tag-generation hash in a namespace uses the same hash tag:

```text
<prefix>:tagged:{<SHA-256 of prefix>}:<SHA-256 of logical key>:version
<prefix>:tagged:{<SHA-256 of prefix>}:<SHA-256 of logical key>:data
<prefix>:tagged:{<SHA-256 of prefix>}:<SHA-256 of logical key>:version:tags
<prefix>:tagged:{<SHA-256 of prefix>}:tag-generations
```

The opaque Version snapshot combines the key generation with all registered tag generations. Adding membership changes the key generation, so an earlier writer cannot omit the new relationship. Conditional writes compare every captured generation atomically. InvalidateTags updates all requested labels atomically and publishes one receipt; it does not enumerate records. An invalidated payload is removed lazily on its next read.

A source load whose conditional write is rejected still returns its successful value, but its local result remains stale and increments WriteConflicts. This preserves usable data without marking a snapshot from an obsolete generation fresh, including when a notification was missed.

Missing key, membership, or tag-generation metadata cannot grant an old writer permission to restore a valid payload. Random tokens, membership initialization checks, and snapshot confirmation handle metadata recreation. Restoring older Redis snapshots or losing acknowledged writes during failover can still roll back generations; the protocol does not add durability beyond Redis.

One namespace occupies one cluster slot in tag mode. This enables atomic cross-key label checks but concentrates that namespace's traffic on one primary. Split independent tenant namespaces when distribution is required; a tag operation cannot span those namespaces atomically. Enabling tags uses a separate physical layout and notification channel, so it starts a new cache namespace rather than migrating the default layout in place. Deploy all participants with consistent Prefix and EnableTags settings.

The internal membership marker cannot collide with encoded labels. Labels and notification identities preserve arbitrary Go string bytes using base64 JSON representations. Application queries continue to use their original exact strings.

## Connection gaps and freshness limits

Pub/Sub is asynchronous and has no replay log. Initial subscription admission is followed by a local scope reset, repairing any pre-subscription gap. A detected transport failure causes one reset for that disconnected interval. A successful resubscription causes another reset, invalidating any result installed while notifications were unavailable. Malformed messages also cause a reset rather than being silently discarded.

The adapter buffers 32 events and uses cancellation-aware backpressure. It does not use go-redis's channel API that can silently drop messages after a send timeout. Slow consumers can still cause the Redis connection to be interrupted by server output-buffer limits; reconnection resets repair that gap. Network failure detection is not instantaneous. Normal StaleTime and shared absolute expiry remain the freshness bounds while notification delivery is delayed or unavailable.

Tag generations are also checked on reads and writes independently of Pub/Sub. Notifications accelerate local invalidation; they are not the sole correctness mechanism. Time passing alone does not publish updates or start polling. There is no synchronous all-instance acknowledgement or distributed lock.
