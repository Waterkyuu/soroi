<div align="center">
  <img src="./assets/soroi-ribbon.png" alt="Soroi" width="160" />

  <h1>Soroi</h1>
  <p lang="ja"><em>揃い（そろい）</em></p>

  <p><strong>Manage data queries, request deduplication, cache reads and writes, retries, and automatic batching</strong></p>
  <p>A typed, dependency-free query client for Go 1.22 and later</p>
  <p>Share data across components, combine duplicate requests, and observe query state.</p>

  <p>
    <a href="https://waterkyuu.github.io/soroi/"><img src="https://img.shields.io/badge/Docs-soroi-ff8c1a.svg" alt="Docs"/></a>
    <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT License"/></a>
    <a href="https://pkg.go.dev/github.com/Waterkyuu/soroi"><img src="https://pkg.go.dev/badge/github.com/Waterkyuu/soroi.svg" alt="Go Reference"/></a>
  </p>
  <p><strong>English</strong> · <a href="./README.zh-CN.md">简体中文</a> · <a href="./README.ja-JP.md">日本語</a> · <a href="./README.ko-KR.md">한국어</a> · <a href="./README.es-ES.md">Español</a> · <a href="./README.fr-FR.md">Français</a></p>
  <p><a href="#features">Features</a> · <a href="#install">Install</a></p>
</div>

![Performance console](./assets/soroi-benchmark-console.gif)

## Install

```sh
go get github.com/Waterkyuu/soroi
```

## Why use soroi?

If you like how tanstack query manages query state, singleflight merges duplicate requests, otter caches data in memory, dataloader batches reads, retry-go backs off between retries, or semaphore limits concurrency, you’ll like soroi ❤️.

It’s a fast, powerful, and lightweight all-in-one query library for Go. It gives you the tools to manage queries, retry failed requests, merge duplicate requests, poll for updates, and refresh data automatically.

| Library | What it does | How soroi handles it |
| --- | --- | --- |
| tanstack query | Tracks queries, mutations, and background refreshes | `Query` shares state across subscribers. `Mutation` can refresh related queries after a write. |
| singleflight | Shares one in-flight call per key | Concurrent `Fetch` and `Query` calls for the same key share a load. |
| otter v2 | Loads, refreshes, and expires cached data | `StaleTime` controls freshness, `MaxAge` limits data age, and `GCTime` removes idle entries. |
| ristretto | Uses admission and eviction policies to manage a cost budget | `MaxEntries` bounds the number of retained results with LRU eviction. |
| dataloader | Combines individual key lookups into a single batch | `Batcher` groups distinct keys. `LoadMany` returns results in input order. |
| gocache | Chains cache stores | `SharedStore` connects the local cache to a shared store such as Redis. |
| retry-go | Retries failed operations with backoff | `RetryIf` selects retryable errors and `RetryDelay` controls the delay. |
| semaphore | Limits concurrent access to a resource | `Executor` bounds both concurrent work and the waiting queue. |

When shoppers follow a link to the same product, their page requests can share a single catalog read. The Go server uses the SKU as the cache key, so later visitors can reuse the description and specifications.

### Performance

The [v0.4.0 benchmarks](https://github.com/Waterkyuu/soroi/releases/tag/v0.4.0) used 8 workers and the default cache policy. Each test measured either cache hits or overwrites on preloaded keys.

| Operation | 1 hot key | 1,024 keys |
| --- | ---: | ---: |
| Read (`Get`) | **3.561 ns/op** (280.82 M ops/s) | **5.8815 ns/op** (170.02 M ops/s) |
| Write (`Set`) | **203.55 ns/op** (4.91 M ops/s) | **42.56 ns/op** (23.50 M ops/s) |

<sub>Apple M3 Pro · Go 1.27.1 · Median of four 300 ms runs. Rates show aggregate throughput across all 8 workers.</sub>

## Features

### Queries and subscriptions

- [Type-safe request sharing](./docs/queries.en-US.md) — One client handles multiple result types. Concurrent callers share a load per key and can cancel their wait through `context`.
- [Query state](./docs/queries.en-US.md) — Read `Snapshot()` or subscribe to `Updates()` for loading, refreshes, and errors. Available data stays visible if a refresh fails.
- [Multiple subscriptions](./docs/queries.en-US.md) — `Queries` preserves input order. `QueriesWithCombine` projects the states into a result of your own type.
- [Subscription polling](./docs/query-options.en-US.md#subscription-polling) — Subscribers to a key share the shortest positive `RefetchInterval`. Polling skips busy ticks and stops when the last enabled polling subscriber leaves.
- [Infinite queries](./docs/infinite-queries.en-US.md) — `InfiniteQuery` appends cursor-based pages and refreshes the loaded sequence, retaining existing pages on failure.
- [Reusable definitions](./docs/query-options.en-US.md) — Share keys, loaders, and options with `QueryDefinition`. Control automatic loading with `Disable` and `SetEnabled`.
- [Retries and timeouts](./docs/query-options.en-US.md) — Set retry conditions, backoff, and timeouts per caller with `QueryOptions`.
- [Automatic batching](./docs/batching.en-US.md) — `Batcher` groups requests for distinct keys. `LoadMany` takes a list of keys and returns per-key results in input order.

### Caching and synchronization

- [Reads and prefetching](./docs/cache.en-US.md) — `Fetch` waits for fresh data, `Prefetch` warms the cache, and `FetchWithExpiry` preserves an absolute freshness deadline.
- [Cache access](./docs/cache.en-US.md) — `Get` reads a retained value, `GetState` returns the full state, and `Set` publishes a replacement to subscribers.
- [Capacity and lifecycle](./docs/cache.en-US.md) — `MaxEntries` limits capacity with LRU eviction. `StaleTime` controls freshness, `MaxAge` bounds data age, and `GCTime` removes idle state.
- [Atomic updates](./docs/updates.en-US.md) — `Update` transforms a cached value. Concurrent changes return `ErrUpdateConflict` and leave the newer result intact.
- [Mutations](./docs/mutations.en-US.md) — Observe writes with `Mutation`, synchronize the cache on success, and optionally wait for related refreshes. Write and synchronization errors are reported separately.
- [Invalidation and refresh](./docs/invalidation.en-US.md) — `Invalidate` marks data stale and refreshes actively observed queries. `InvalidateAndWait` waits for each key’s outcome.
- [Query tags](./docs/query-tags.en-US.md) — Group details, lists, and totals under one tag to refresh them together while keeping each cache entry independent.
- [Query filters](./docs/query-filters.en-US.md) — Select by key, tag, or predicate with `QueryFilter` to invalidate, wait for refreshes, cancel loads, or remove results.
- [Shared cache](./docs/shared-cache.en-US.md) — The optional Redis adapter supports cross-process reuse, codecs, conditional writes, and fallback to the source.
- [Cross-instance invalidation](./docs/shared-invalidation.en-US.md) — Invalidate remote keys or tags. Other instances receive notifications through `WatchShared` and update their local queries.

### Concurrency and observability

- [Executor limits](./docs/execution.en-US.md) — Queries, mutations, and batches can share an `Executor`. `MaxConcurrent` caps active work, `MaxQueued` bounds the FIFO queue, and excess calls return `ErrQueueFull`.
- [Observability](./docs/observability.en-US.md) — `client.Stats()` reports cache hits, merged requests, load duration, failures, retries, and cleanup counts.
- [Diagnostic events](./docs/events.en-US.md) — Use `SubscribeEvents` to trace load triggers, data sources, request joins, and discarded results by key.

## Get started

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main shares one client across two queries with different result types.
func main() {
	ctx := context.Background()
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()

	loadName := func(context.Context) (string, error) {
		fmt.Println("loading name")
		return "Retro", nil
	}
	loadStock := func(context.Context) (int, error) {
		fmt.Println("loading stock")
		return 10, nil
	}

	for range 2 {
		name, err := soroi.Fetch(ctx, client, "retro:name", loadName)
		if err != nil {
			log.Fatal(err)
		}
		stock, err := soroi.Fetch(ctx, client, "retro:stock", loadStock)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s · %d in stock\n", name, stock)
	}
}
```

```text
loading name
loading stock
Retro · 10 in stock
Retro · 10 in stock
```

One client handles both `string` and `int` results. Each key has its own type, and `Fetch` infers it from the loader. Both reads hit the cache on the second pass.

## Where can you use soroi? Anywhere!

Find all the examples below in the [`examples`](./examples/) directory.

### Desktop

<sub>This desktop app is built with MyGo v1.0.0-beta.10.</sub>

#### Cached pagination

Each page has its own key, such as `projects/page/1`. Opening pages 1 and 2 makes two source requests. Go back to page 1 or reopen the project list. `Snapshot()` displays the cached rows immediately, and **Source requests** stays at **2**.

![Cached pagination](./assets/soroi-mygo-cache.gif)

#### Automatic refresh by tag

The project details and the pending count use different keys but share the `project:northstar` tag. **Approve project** invalidates that tag once. Both cards keep their previous values while refreshing, then the status changes to **Approved** and the pending count drops from **1 to 0**.

![Automatic refresh by tag](./assets/soroi-mygo-auto-refresh.gif)

#### Request deduplication across views

The overview, project picker, and quick preview each subscribe to `projects/page/1`. The first subscription starts the request. The other two join it. All three views receive the same result, and `client.Stats()` records **2 merged requests and 1 load**.

![Request deduplication across views](./assets/soroi-mygo-request-merging.gif)

### Mobile

<sub>Fyne v2.8.3 mobile preview · Sample timetable</sub>

Scroll through trains from Fujisawa to Kamakura in [Kumo Rail](./examples/mobile/). `soroi.InfiniteQuery` loads five more departures as you reach the bottom. Save the **09:00** train and go back. The star appears immediately, and you can keep browsing from the same spot without reloading the list.

<img src="./assets/soroi-mobile.gif" width="380" alt="Loading later trains to Kamakura, saving the 09:00 departure and returning to the same spot" />

#### Live destination search

<sub>Fyne mobile preview with live results from Open-Meteo</sub>

Watch the [destination picker](./examples/mobile/search/) as **Kama** becomes **Kamaku**, then **Kamakura**. The first two HTTP requests were already on the wire when `Client.Cancel` stopped them. The third returned **200 OK**. Searching for **Kamakura** again hit the cache. [View the recorded events](./assets/soroi-mobile-search.csv).

<img src="./assets/soroi-mobile-search.gif" width="380" alt="Three HTTP requests, two cancellations, one success and a cache hit" />

### TUI

#### [GitHub Actions monitor](./examples/tui/github_action/)

Watch six Go and six Rust repositories. At startup, soroi’s `Executor` runs **3 GitHub API requests** and queues **9**. As each request finishes, the next one starts. Watch `Queued` fall to zero while `Active` stays at `3/3`. The opening sequence plays at one-third speed.

![Three active GitHub reads and nine queued requests in Rex](./assets/soroi-tui-github-action.gif)

#### [Docker container manager](./examples/tui/lazydocker/)

Use **↑/↓** to switch containers and watch `QUERIES`. The list stays subscribed while the stats subscription moves from `docs-preview` to `edge-proxy`. After the proxy stops and starts again, only `containers` and `stats/edge-proxy` show `Refreshed` under `AFTER STOP` and `AFTER START`.

![Switching Docker subscriptions and refreshing two related queries in Rex](./assets/soroi-tui-lazydocker.gif)

### Web server

<sub>This web server uses Go’s net/http package.</sub>

The [product API](./examples/server/) uses `soroi.Fetch` to share reads by SKU. An `Executor` allows two catalog calls at a time and queues one more. When the queue fills, a new cold SKU receives **HTTP 503**. Cache hits and requests joining an existing read need no extra slot.

![Product traffic, cache hits and bounded catalog reads](./assets/soroi-server.gif)

#### GraphQL recommendations

Four recommended products come from three brands. The Go resolvers collect the brand IDs and call `Batcher.LoadMany` once. Each card gets the right name in display order.

![Four product cards share one brand directory lookup](./assets/soroi-server-graphql.gif)

#### Next.js 16.5

<sub>This example pairs a Next.js 16.5.1 page written in TypeScript with a Go route.</sub>

In the [waveform editor](./examples/next/), select seconds 4–8, zoom in, loop the selection and export a WAV clip. The Go route **scans the track once**. The overview and detail view share the same peak index through `soroi.Fetch`, even as you change the zoom level.

![Selecting and looping four seconds of audio while the scan count stays at one](./assets/soroi-next.gif)

[Watch with sound](./assets/soroi-next.mp4)

### Local Go Server

<sub>Wails v3.1.0 connects two React 19 windows to one Go service in the desktop process.</sub>

In the [Git client](./examples/wails/), stage `shortcuts.ts` on the left. The right window immediately shows **2 staged** and the commit history stays unchanged. Click **Commit staged (2)**. The working tree clears, the new commit appears at the top of History, and both windows show the same HEAD.

![The Git workspace and history share status and refresh together after a commit](./assets/soroi-wails.gif)

### MCP

<sub>The server and client use the MCP Go SDK v1.9.0.</sub>

**[PR review assistant](./examples/mcp/)**

Why is PR #42 blocked? The integration check timed out connecting to the test database. Once the database recovers, the reviewer asks the assistant to rerun the check and report whether the PR is ready to merge.

#### MCP server

The status panel and both diagnostic tools share **one CI report read**. When CI accepts the rerun, the server invalidates the old report so the panel can show `RUNNING` immediately.

```mermaid
flowchart LR
    readiness[get_merge_readiness] --> fetch["soroi.Fetch"]
    failures[get_failed_checks] --> fetch
    fetch -->|Load report| ci["CI API"]
    rerun[rerun_failed_checks] --> ci
    ci -->|Rerun accepted| invalidate["soroi.Client.Invalidate"]
```

#### MCP client

On completion, the panel and the follow-up task share **one MCP resource read**. The assistant then checks approval and merge conflicts before reporting that the PR is ready.

```mermaid
flowchart TD
    updated["notifications/resources/updated"] --> invalidate["cache.Invalidate(uri)"]
    invalidate --> read["resources/read × 1"]
    read --> panel["Status panel"]
    read --> task["Follow-up task"]
    task -->|PASSED| readiness[get_merge_readiness]
    task -->|FAILED| failures[get_failed_checks]
```

### Redis

<sub>This example connects to Redis with go-redis v9.23.0.</sub>

soroi caches results in process memory. In the two-client example, the optional Redis adapter lets two clients share one user profile.

```text
source: loading user 7
A first: Alice, shared hits: 0
B first: Alice, shared hits: 1
A again: Alice, shared hits: 1
```

A loads the user from the source. B finds the result in Redis. A reads it again from local memory.

## Contributing

Bug reports, patches, documentation improvements, and performance work are welcome. For a bug, include a minimal example and the behavior you expected. For a performance change, share [before-and-after benchmarks](./benchmarks/cache_matrix/) for the same workload.

The [contribution guide](./CONTRIBUTING.md) covers local setup, tests, and pull requests. Please follow the [code of conduct](./CODE_OF_CONDUCT.md) in community discussions. To report a vulnerability privately, see the [security reporting guide](./SECURITY.md).

## License

Soroi is released under the [MIT License](./LICENSE). You may use, modify, and distribute it, including commercially. Include the copyright and permission notices in all copies or substantial portions of the software.
