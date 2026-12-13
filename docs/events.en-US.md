# Diagnostic events and request tracing

[简体中文](events.zh-CN.md)

A product card reads twice. Counters show one load. Find out who started it, why it was needed and whether the second read joined it or hit the cache.

## Event subscriptions and key filters

Subscribe to events for `product:42` before the first read to capture the load from its start.

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()

events, err := client.SubscribeEvents(soroi.EventOptions{
	Key:    "product:42",
	Buffer: 16,
})
if err != nil {
	panic(err)
}
defer events.Close()
```

`SubscribeEvents` observes future decisions. The key filter keeps unrelated products out. A buffer of 16 is enough for this small trace. In a service, consume the channel concurrently and avoid logging sensitive keys.

## Load events and cache hits

Read twice within the freshness window to compare the initial load with a cache hit.

```go
load := func(context.Context) (string, error) { return "product 42", nil }
for range 2 {
	if _, err := soroi.Fetch(context.Background(), client, "product:42", load); err != nil {
		panic(err)
	}
}
```

## Event correlation and load IDs

Closing the example client lets the loop drain and terminate. To end only a diagnostic session on a long-lived client, close the subscription instead.

```go
client.Close()
for event := range events.Events() {
	fmt.Printf("%v %s load=%d source=%s reason=%s joined=%d attempts=%d\n",
		event.Key, event.Kind, event.LoadID, event.Trigger, event.Reason, event.Joined, event.Attempts)
}
fmt.Printf("dropped=%d\n", events.Dropped())
```

```text
product:42 load_started load=1 source=fetch reason=missing joined=0 attempts=0
product:42 load_finished load=1 source=fetch reason=missing joined=0 attempts=1
product:42 cache_hit load=0 source=fetch reason=fresh joined=0 attempts=0
<nil> client_closed load=0 source=none reason=client_closed joined=0 attempts=0
dropped=0
```

The first two records share `LoadID=1`. `reason=missing` explains the first call. The next read has `reason=fresh` and no load ID. The final record belongs to the client and passes even a key filter.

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

// main records loading and cache reuse for a single query key.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()

	events, err := client.SubscribeEvents(soroi.EventOptions{
		Key:    "product:42",
		Buffer: 16,
	})
	if err != nil {
		panic(err)
	}
	defer events.Close()

	load := func(context.Context) (string, error) { return "product 42", nil }
	for range 2 {
		if _, err := soroi.Fetch(context.Background(), client, "product:42", load); err != nil {
			panic(err)
		}
	}

	// The example buffers four events; services should consume the stream concurrently.
	client.Close()
	for event := range events.Events() {
		fmt.Printf("%v %s load=%d source=%s reason=%s joined=%d attempts=%d\n",
			event.Key, event.Kind, event.LoadID, event.Trigger, event.Reason, event.Joined, event.Attempts)
	}
	fmt.Printf("dropped=%d\n", events.Dropped())
}
```

</details>

## Late responses and discarded results

A refresh starts, then a push calls `Set` with a newer price. When the older response arrives, look for `EventResultDiscarded` and `ReasonSet` on that load. Counting successful callbacks alone would miss this distinction.

If `Dropped()` grows, narrow the filter, consume faster or increase the buffer. A gap in `Sequence` alone can come from filtering. The stream is unsuitable for auditing transactions.

| Field | Default | Contract |
| --- | --- | --- |
| `Key` | `nil` | `nil` observes all keys; other values select an exact key |
| `Buffer` | `128` | Maximum unread records; zero selects the default |

If subscription fails, check for `ErrInvalidEventOptions` (negative buffer), `ErrInvalidKey` (an unusable exact key) or `ErrClosed` (client already closed).

## Event fields

| Field | Contract |
| --- | --- |
| `Sequence` | Client-wide emitted event sequence; filtering and drops can leave gaps |
| `Time` | Observation time using `Options.Clock` |
| `Key` | Query key; nil for `EventClientClosed` |
| `Kind` | Event type |
| `LoadID` | Client-local shared operation ID; zero when no load is associated |
| `Trigger` | API decision that triggered the operation |
| `Reason` | Cache decision, removal, or discard cause |
| `Joined` | Accumulated additional joins to the operation |
| `Attempts` | Actual loader invocations, including the initial attempt and retries |
| `Duration` | Total time at completion, including scheduling and retry waits; measured independently of `Options.Clock` |
| `Err` | Retained cache error, previous retry failure, or final load error |
| `Applied` | Whether a completed outcome was installed in shared cache state |

## Event types

`Kind.String()` returns the log label below.

| Type | Log label | Condition |
| --- | --- | --- |
| `EventCacheHit` | `cache_hit` | A query decision reused an outcome considered fresh by its consumer |
| `EventLoadStarted` | `load_started` | A new shared operation was registered |
| `EventLoadJoined` | `load_joined` | Another consumer joined an active load |
| `EventRetryStarted` | `retry_started` | An additional attempt began; `Err` contains the previous failure |
| `EventLoadFinished` | `load_finished` | A load completed, including failure and cancellation |
| `EventResultDiscarded` | `result_discarded` | A completed outcome was not applied to shared cache state |
| `EventInvalidated` | `invalidated` | An existing key was explicitly marked stale |
| `EventCacheRemoved` | `cache_removed` | Retained data or an error was cleared, or data reached `MaxAge` |
| `EventLocalWrite` | `local_write` | `Set` successfully installed a local value |
| `EventClientClosed` | `client_closed` | The Client closed; broadcast to every subscription, including exact-key filters |

`Get`, `GetState`, and `Snapshot` do not emit cache-hit events. They can emit removal when they discover data beyond `MaxAge`. Rejected API calls and removal of an absent key or an empty type binding emit no event. A live handle can preserve its type binding after `Remove` or `Clear`; repeating either operation emits no additional removal event until data or an error is installed again.

## Operation sources and reasons

### Sources

| `Trigger` | Operation |
| --- | --- |
| `TriggerFetch` | `Fetch`, `FetchWithExpiry` |
| `TriggerQuery` | Automatic loading or cache reuse when constructing an enabled `Query` or `InfiniteQuery` |
| `TriggerEnable` | `SetEnabled(true)` transitioning from disabled to enabled |
| `TriggerRefetch` | `QueryHandle.Refetch` or `InfiniteQueryHandle.Refetch` |
| `TriggerInvalidate` | Explicit invalidation and its automatic refresh |
| `TriggerPrefetch` | `Prefetch` |
| `TriggerPoll` | Fixed-interval refresh scheduled by an enabled subscription |
| `TriggerFetchNextPage` | `InfiniteQueryHandle.FetchNextPage`, including an explicit first-page load |
| `TriggerNone` | Local writes, cache removals, Client closure, and other non-query transitions |

Retries and completions retain the original load initiator. Joins record the joining consumer's source. An invalidation event uses `TriggerInvalidate` without implying that a refresh started.

### Reasons

| `Reason` | Log label | Contract |
| --- | --- | --- |
| `ReasonFresh` | `fresh` | This consumer can reuse cached data |
| `ReasonMissing` | `missing` | No usable cached result is available |
| `ReasonExpired` | `expired` | This consumer's freshness deadline was reached |
| `ReasonInvalidated` | `invalidated` | Explicit invalidation requires fresh data |
| `ReasonPreviousFailure` | `previous_failure` | An earlier failed load left the outcome stale |
| `ReasonRefetch` | `refetch` | `Refetch` or subscription polling requires another load |
| `ReasonCapacity` | `capacity` | LRU eviction enforced `MaxEntries` |
| `ReasonInactive` | `inactive` | Idle collection reached `GCTime` |
| `ReasonMaxAge` | `max_age` | Data reached its maximum available age |
| `ReasonRemove` | `remove` | One key was explicitly removed |
| `ReasonClear` | `clear` | The cache was explicitly cleared |
| `ReasonSet` | `set` | A local write superseded older work |
| `ReasonCancel` | `cancel` | Caller cancellation, a deadline, or `Client.Cancel` discarded the outcome |
| `ReasonClientClosed` | `client_closed` | The Client ended its lifetime |
| `ReasonNone` | `none` | No applicable reason |

Ordinary freshness is evaluated per consumer. The same key can produce `fresh` for one consumer and `expired` for another. A failed `FetchWithExpiry` with a future deadline can retain fallback data and its error: cache-hit events preserve `Err`, and subsequent expiration reports `expired`.

Removal history lives only in the stream. Capacity eviction emits `cache_removed reason=capacity`; a subsequent load reports `missing`. When `MaxAge` removes data but its type binding remains, subsequent loading reports `max_age`.

## Load correlation and counts

Start, joins, retries, completion, and discard share a `LoadID`. In-flight invalidation also carries that ID; other cache transitions use zero. IDs are allocated without subscribers, allowing later subscribers to correlate subsequent events.

`Joined` counts additional joins and excludes the initiator. A completion with `Joined: 3` represents three extra joins. It does not count distinct users, current waiters, or passive handles. Canceled joins remain counted.

If owner cancellation causes surviving callers to start replacement work, the replacement has its own ID and join count. `Stats().MergedRequests` retains its existing per-call counting rules.

`Attempts` counts per-key loader invocations without inferring SQL or HTTP activity. With a `Batcher`, multiple key loaders can share one bulk callback.

## Applied and discarded outcomes

`EventLoadFinished.Applied` indicates installation in shared cache state. An installed error or a result kept stale by in-flight invalidation still counts as applied. This field does not indicate success or permanent retention.

An unapplied outcome emits `EventLoadFinished` with `Applied: false`, followed by `EventResultDiscarded`. Discard causes include cancellation, `Set`, `Remove`, and `Clear`. Late outcomes cannot overwrite replacement state.

## Delivery and closure

- Publication does not wait for consumers or invoke application logging callbacks.
- Full buffers drop new events. `Dropped()` reports cumulative loss; previously buffered records remain ordered.
- `Sequence` increases across emitted Client events. Subscriptions receiving the same event see the same sequence and timestamp; filtering and drops leave gaps.
- Multi-key operations emit one event per selected key. Map-based selection has no guaranteed key order.
- `EventSubscription.Close()` and `Client.Close()` close the corresponding channels. Buffered events remain readable after closure.
- Client closure attempts to send `EventClientClosed`. A full buffer can drop that record, but the channel still closes.
- `Client.Close()` does not wait for loaders that ignore cancellation. Late completions are not delivered to closed subscriptions.

Delivery is bounded and intended for logging and diagnostics. Monitor `Dropped()` when completeness matters; the stream does not guarantee lossless auditing.
