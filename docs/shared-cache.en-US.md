# Shared result caching across instances

[简体中文](shared-cache.zh-CN.md)

Two instances need Alice’s profile. A already queried the database. B has an empty local cache. Let B read the saved result without calling the database a second time.

## Example setup

The core package supports Go 1.22+. This example requires Go 1.26+, the separate `github.com/Waterkyuu/soroi/store/redis` adapter and `github.com/redis/go-redis/v9`. Import the adapter as `redistore`. Applications can depend on both modules directly.

Use a disposable writable Redis instance at `127.0.0.1:16379` with Lua scripts enabled. The complete program resets only its demo key under the `soroi-quickstart` prefix. The [Redis examples](../examples/redis/) include local server setup instructions.

<a id="minimal-two-client-demo"></a>

## Cache reuse across clients

A and B each own a client. After A loads the profile, B reads the same result from Redis.

```text
A: Alice, source calls: 1
B: Alice, source calls: 1
shared hits: 1
```

Look at the last two lines together. The source count stays at one and the shared hit count reaches one. Only the serialized `User` crosses the process boundary. Each client owns its own state and subscriptions.

```go
// User contains the profile fields shared between service instances.
type User struct {
	// Name is the user's display name.
	Name string
}
```

## Redis storage adapter

Declare `User` at package scope. The following snippets share one `main` function. Create the connection first and pass it to the adapter. Use a separate prefix for production data.

```go
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()

// The application owns the Redis connection and closes it at shutdown.
remote := redis.NewClient(&redis.Options{
	Addr: "127.0.0.1:16379", ContextTimeoutEnabled: true,
	DialTimeout: time.Second, ReadTimeout: time.Second,
	WriteTimeout: time.Second, MaxRetries: -1,
})
defer func() { _ = remote.Close() }()
if err := remote.Ping(ctx).Err(); err != nil {
	panic(err)
}
// Store adapts the borrowed connection to soroi operations in this namespace.
store, err := redistore.New(remote, redistore.Options{Prefix: "soroi-quickstart"})
if err != nil {
	panic(err)
}
```

`Ping` tests connectivity. `redistore.New` wraps the connection as a `SharedStore`. The application owns the connection and closes it after both local clients.

## Shared cache identity and serialization format

Both instances use the same shared key and encoding format. `TTL` limits the record’s lifetime in Redis.

```go
shared, err := soroi.NewSharedCache(store, soroi.SharedCacheOptions[User]{
	// Key identifies this tenant's user profile across service instances.
	Key: "tenant:42:user:7:v1",
	// Format must match the schema and encoding expected by every reader.
	Format: "user.json.v1",
	// TTL caps shared freshness and retention from source completion.
	TTL: 5 * time.Minute,
	// Timeout bounds each store call, not the source Fetcher.
	Timeout: 200 * time.Millisecond,
})
if err != nil {
	panic(err)
}
```

The shared key includes tenant, user and schema version. `Format` identifies the encoding. Clients sharing the key must agree on both the result and its representation. The TTL limits reuse even if the receiving client would accept older data.

## Shared cache binding for query definitions

The example clears the demo record to make the first read reproducible. Omit that reset in the application. The counter belongs inside the loader, after both cache checks.

```go
if err := shared.Invalidate(ctx); err != nil {
	panic(err)
}
var source atomic.Value
source.Store(User{Name: "Alice"})
var calls atomic.Int64
// Definition connects the shared rules to a local query identity and source.
definition, err := soroi.QueryDefinition("tenant:42:user:7", func(context.Context) (User, error) {
	calls.Add(1)
	return source.Load().(User), nil
})
if err != nil {
	panic(err)
}
definition.Shared = shared
```

```go
a := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
b := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer a.Close()
defer b.Close()

first, err := definition.Fetch(ctx, a)
if err != nil {
	panic(err)
}
fmt.Printf("A: %s, source calls: %d\n", first.Name, calls.Load())

second, err := definition.Fetch(ctx, b)
if err != nil {
	panic(err)
}
fmt.Printf("B: %s, source calls: %d\n", second.Name, calls.Load())
fmt.Printf("shared hits: %d\n", shared.Stats().Hits)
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
	redistore "github.com/Waterkyuu/soroi/store/redis"
	"github.com/redis/go-redis/v9"
)

// User contains the profile fields shared between service instances.
type User struct {
	// Name is the user's display name.
	Name string
}

// main demonstrates a source read followed by reuse in a separate local Client.
func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// The application owns the Redis connection and closes it at shutdown.
	remote := redis.NewClient(&redis.Options{
		Addr: "127.0.0.1:16379", ContextTimeoutEnabled: true,
		DialTimeout: time.Second, ReadTimeout: time.Second,
		WriteTimeout: time.Second, MaxRetries: -1,
	})
	defer func() { _ = remote.Close() }()
	if err := remote.Ping(ctx).Err(); err != nil {
		panic(err)
	}
	// Store adapts the borrowed connection to soroi operations in this namespace.
	store, err := redistore.New(remote, redistore.Options{Prefix: "soroi-quickstart"})
	if err != nil {
		panic(err)
	}

	// Bind one User record's identity and caching rules to the Redis adapter.
	// Construction validates configuration without reading or writing Redis.
	shared, err := soroi.NewSharedCache(store, soroi.SharedCacheOptions[User]{
		// Key identifies this tenant's user profile across service instances.
		Key: "tenant:42:user:7:v1",
		// Format must match the schema and encoding expected by every reader.
		Format: "user.json.v1",
		// TTL caps shared freshness and retention from source completion.
		TTL: 5 * time.Minute,
		// Timeout bounds each store call, not the source Fetcher.
		Timeout: 200 * time.Millisecond,
	})
	if err != nil {
		panic(err)
	}
	// Reset only this demonstration record so repeated runs have the same output.
	if err := shared.Invalidate(ctx); err != nil {
		panic(err)
	}

	// A concurrency-safe in-memory source stands in for a database or API.
	var source atomic.Value
	source.Store(User{Name: "Alice"})
	var calls atomic.Int64
	// Definition connects the shared rules to a local query identity and source.
	definition, err := soroi.QueryDefinition("tenant:42:user:7", func(context.Context) (User, error) {
		calls.Add(1)
		return source.Load().(User), nil
	})
	if err != nil {
		panic(err)
	}
	definition.Shared = shared

	// Both Clients use the same shared configuration and keep separate local results.
	a := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	b := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer a.Close()
	defer b.Close()

	first, err := definition.Fetch(ctx, a)
	if err != nil {
		panic(err)
	}
	fmt.Printf("A: %s, source calls: %d\n", first.Name, calls.Load())

	second, err := definition.Fetch(ctx, b)
	if err != nil {
		panic(err)
	}
	fmt.Printf("B: %s, source calls: %d\n", second.Name, calls.Load())
	fmt.Printf("shared hits: %d\n", shared.Stats().Hits)
}
```

</details>

## Freshness of shared records

B inherits the source completion time recorded by A. The timeline assumes a one-minute local freshness window.

| Time | Observation |
| --- | --- |
| 12:00:00 | A reads the source. Local freshness is one minute and Redis TTL is five minutes. |
| 12:00:30 | B restores Alice with 30 seconds of freshness remaining. |
| 12:01:00 | B needs fresh data. The Redis record may still exist, but its source timestamp is too old for this policy. |

## Cross-instance reads after a write

Append the following code at the end of `main` in the complete example. Simulate a database commit, then invalidate the Redis record and A’s local query with `definition.InvalidateShared(ctx, a)`. B reads again within the one-minute freshness window.

```go
source.Store(User{Name: "Bob"})
if err := definition.InvalidateShared(ctx, a); err != nil {
	panic(err)
}
updated, err := definition.Fetch(ctx, a)
if err != nil {
	panic(err)
}
cached, err := definition.Fetch(ctx, b)
if err != nil {
	panic(err)
}
fmt.Printf("after write: A=%s B=%s source calls=%d\n", updated.Name, cached.Name, calls.Load())
```

```text
after write: A=Bob B=Alice source calls=2
```

B has no invalidation listener and still hits its own cache. Even after A writes Bob back to Redis, B can read Alice. For faster propagation, [subscribe to invalidations](shared-invalidation.en-US.md#invalidation-subscriptions-and-cache-warming).

`Set` updates one client only. Concurrent cold misses in separate processes can both reach the source.

<a id="protect-the-source-during-cache-failures"></a>

## Source protection during cache failures

A Redis timeout can turn a cache hit into a database read. Bound each store call with `SharedCacheOptions.Timeout` and protect the fallback with an [Executor](execution.en-US.md). Consider a closed Redis connection and a single execution slot occupied by the first source read. A local hit still works. A second uncached key is rejected.

The separate [failure protection example](../examples/redis/failure_protection/) produces this output. It simulates a failure with a closed connection, so the disposable Redis server can stay running.

```text
local hit: cached
second rejected: true
first: loaded
source calls: 1
rejected: 1
shared read errors: 1
```

Check `shared.Stats()` independently of `client.Stats()`. `ReadErrors` signals store failures. `WriteConflicts` can indicate invalidation overtook the load. A successful source read alone does not prove the remote write succeeded.

## Shared cache statistics and fallback diagnostics

`shared.Stats()` returns `SharedStats` across all clients using this shared cache. Local hits leave it unchanged. Compare two snapshots around the request.

| Counter that increased | What to check |
| --- | --- |
| `Misses`, `DecodeErrors` | The record may be missing, too old or incompatible. Check `Format` and the codec when decoding fails. |
| `Bypasses` | An invalidation or forced refresh can skip shared data deliberately. |
| `EncodeErrors`, `WriteErrors` | The first client can serve a successful load even when the next client cannot reuse it. |
| `InvalidationErrors` | Check the error returned by the invalidation call. `LastError` keeps the latest failure even after recovery. |

`NewSharedCache` checks its options before any I/O. A nil store, empty key or format, nonpositive TTL or negative timeout returns `ErrInvalidSharedCache`.

## Shared cache options

### Query identity and serialization

| Field | Purpose | Required or default | Constraints |
| --- | --- | --- | --- |
| `Definition.Key` | Query identity within this Client | Required | Use a supported comparable value containing result-affecting tenant, permission, and parameter scope; use consistent result types and loading configurations for the same key |
| `Definition.Shared` | Connect the query to shared caching | Default nil: local caching only | The `V` in `SharedCache[V]` matches the query result type |
| `SharedCacheOptions.Key` | Cross-instance record identity | Required nonempty string | Not derived automatically from the local key; the example uses `tenant:42:user:7:v1` |
| `SharedCacheOptions.Format` | Result schema and encoding version | Required nonempty string | The example uses `user.json.v1`; incompatible upgrades also need a new shared key |
| `SharedCacheOptions.Codec` | Encode and decode results | Default `JSONCodec[V]` | JSON preserves only serializable fields; custom `Codec[V]` methods must support concurrent calls |

Key determines whether two callers refer to the same data; Format determines how to interpret it. Incompatible callers using one key replace each other's records and repeatedly load the source even when their formats differ. Format validation is not data migration.

Default JSON supports encodable zero values, empty values, and nil; a cached nil remains a valid result. Unexported fields, functions, channels, and pointer identity are not preserved. Shared keys should contain neither secrets nor identities based on pointer addresses or arbitrary `fmt.Sprint` output.

### Freshness and timeouts

| Field | Purpose | Required or default | Constraints |
| --- | --- | --- | --- |
| `Options.StaleTime` | How long a source result can be reused as fresh | Default 0: immediately stale | Configure a positive value on the Client or query consumer to reuse shared records; the example uses one minute |
| `SharedCacheOptions.TTL` | Maximum shared freshness and storage lifetime from source completion | Required positive duration | The example uses five minutes; hits do not renew it |
| `SharedCacheOptions.Timeout` | Timeout for each shared store call | 0 selects one second; negative is invalid | The example uses 200 milliseconds; it does not bound the Fetcher |

For example, A loads Alice from the source at 12:00:00. B hits Redis at 12:00:30 with a one-minute StaleTime, so B is fresh only until 12:01:00. The hit does not restart freshness. That record cannot be reused as fresh after the deadline even if its Redis TTL has time remaining. With a ten-minute StaleTime and a five-minute shared TTL, freshness still ends at 12:05:00.

GCTime and capacity eviction manage only local data, without deleting Redis records. MaxAge starts when data is installed locally and can remove it earlier; it does not guarantee age measured from the original source read. See [cache and lifecycle](cache.en-US.md).

Timeout bounds each store call separately, not the whole query. Request contexts and query timeout policies still control loading lifetime. Also configure go-redis context, connection, socket, and retry budgets. The example enables ContextTimeoutEnabled and disables driver retries with `MaxRetries: -1`.

### Redis namespaces and optional capabilities

| Field | Purpose | Required or default | Constraints |
| --- | --- | --- | --- |
| `redistore.Options.Prefix` | Isolate Redis namespaces by application or environment | Empty selects `soroi` | Braces are rejected; use your own production namespace |
| `redistore.Options.EnableNotifications` | Publish invalidations and allow watcher subscriptions | Default false | Requires additional Pub/Sub permissions; enable on every publisher |
| `redistore.Options.EnableTags` | Enable remote tag invalidation across keys | Default false | Uses a separate data layout; one namespace occupies one Cluster slot |
| `SharedCacheOptions.ShareTags` | Register Definition.Tags remotely | Default false | Requires enabled store tag support; existing tags on the same shared record are still honored |

See [shared invalidation and tags](shared-invalidation.en-US.md) for notification/tag examples, permissions, watcher cleanup, and Cluster tradeoffs.

## Behavior and limitations

- Reads try fresh local data, then a fresh Redis record, then the source. Newly started forced or invalidation refreshes skip Redis data but still obtain a version for the subsequent conditional write. If the same key is already loading, refresh joins that load without restarting or upgrading it. After a failed refresh, new loads continue to bypass shared data until a successful load or local write replaces the invalidated state.
- Shared reads preserve the original source completion time. Hits do not extend TTL; the end of shared freshness does not immediately remove local stale data. Keep clocks reasonably synchronized across machines; records dated after the reader's current time are treated as misses.
- If a record is invalidated after a load obtains its shared version but before it writes back, that load cannot write its old result back to Redis. A rejected write increments WriteConflicts. Successful source data can still be returned, but the local result remains stale. This protection neither orders database transactions nor orders loaders finishing within the same version.
- Same-key request merging occurs only within one Client, without a distributed lock. Several instances can load the source simultaneously on a shared miss. Shared caching does not persist query errors, subscriptions, or durable query state.
- Set and Update change local data without writing to Redis. `Get`, `GetState`, and `Snapshot` do not read Redis. Remove, Clear, GC, and Client.Close do not delete shared records or publish invalidations.
- The default Redis layout keeps one expiring payload key and one version metadata key without a TTL per shared identity. Metadata still occupies space after data expires; plan capacity by query identity count. After metadata loss, the next read creates a new version and discards orphaned data.
- The adapter uses atomic Lua scripts and places each record's physical keys in one Cluster slot in the default layout. Tests use standalone Redis, without live Cluster or Sentinel failover coverage. Snapshot rollback or failover losing acknowledged writes has no stronger durability guarantee than Redis itself.
- Store and Codec calls run outside the Client lock; an Executor slot covers the entire load. Shared cache failures alone do not trigger query retries; source failures follow the query retry policy. Cancellation is cooperative, so both the driver and Fetcher must honor context.
