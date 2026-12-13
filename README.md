<div align="center">
  <img src="./assets/soroi.webp" alt="soroi" width="700" />

  <h1>soroi</h1>

  <p><strong>English</strong> | <a href="./README.zh-CN.md">简体中文</a></p>

  <p><strong>Manage data queries, request deduplication, cache reads and writes, retries, and automatic batching</strong></p>
  <p>A typed, dependency-free query client for Go 1.22 and later</p>
  <p>Share data across components, combine duplicate requests, and observe query state.</p>

  <p>
    <img src="https://img.shields.io/badge/Go-1.22%2B-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22+" />
  </p>

  <p><a href="#features">Features</a> · <a href="#install">Install</a></p>
</div>

![main versus concurrent-cache-candidates: eight-worker Get, Set, and grouped workflow](assets/cache-8-worker-benchmarks.svg)

[Benchmark setup and limitations](#eight-worker-cached-operations)

## When to use soroi

Use soroi when your Go application needs to coordinate data loading and
synchronization: reuse cached results, share concurrent requests, batch reads,
or refresh related queries after a write.

It fits backend services, CLI/TUI applications, and background workers. You
provide the HTTP requests, database operations, or other loaders; soroi manages
how they execute and how consumers receive their results.

| Application scenario | How soroi helps |
| --- | --- |
| Several handlers or components read the same user, configuration, or resource | Reuse fresh cached data and share in-flight requests for the same key |
| A list or aggregation needs many objects from a backend with a bulk API | Collect different-key loads into batches, or submit known keys with `LoadMany` |
| A successful write must update a detail view and refresh related lists or totals | Coordinate cache updates and invalidation through Mutation; optionally wait for associated refreshes |
| Multiple callers need the same query key, loader, and loading policy | Create reusable definitions with `QueryDefinition` and shared `QueryOptions`; use tags and filters to manage related queries |
| A view or long-running task needs to react to loading, results, errors, and refreshes | Subscribe to typed query updates; inspect diagnostic events to trace execution |
| Reads and writes share a database or service with limited capacity | Bound active callbacks and queued work with a shared `Executor` |

soroi owns query state and local results within one process. Selected queries can
reuse serialized results across processes through an optional
[shared result cache](docs/shared-cache.en-US.md), including a separate Redis adapter.
For simple local values that only need expiration, a TTL cache may be sufficient.

## Features

- **Type-safe shared queries.** Reuse cached results and merge concurrent
  same-key requests across consumers, with context cancellation.
- **Observable query state.** Read snapshots or subscribe to updates for
  loading, background refreshes, and errors while retaining available data after a failed refresh.
- **Multiple query subscriptions.** Combine independent typed definitions with `Queries`, preserve
  ordered per-query states, and optionally project them to a typed result with `QueriesWithCombine`.
- **Subscription polling.** Refresh enabled queries at a fixed `RefetchInterval`, share same-key
  scheduling, and stop scheduling when the last enabled polling subscriber leaves.
- **Infinite queries.** Append cursor-based pages with inferred types, share accumulated data,
  and refresh the loaded sequence while retaining pages after failed requests.
- **Reusable definitions and loading policies.** Share typed query
  definitions; override freshness, retry filters, backoff, and timeouts per consumer; control automatic
  loading with `Disable` and `SetEnabled`.
- **Explicit reads and prefetching.** Wait for fresh data with `Fetch`, warm
  the cache with `Prefetch`, or preserve an absolute freshness deadline with `FetchWithExpiry`.
- **Cache policies and lifecycle.** Read retained values with `Get` or inspect full state with
  `GetState`. Configure freshness, inactive-state GC,
  LRU capacity, and maximum data age; cancel loads, remove results, and close owned resources.
- **Atomic cache updates.** Install typed data with `Set` or transform
  existing data with `Update`, rejecting concurrent changes instead of overwriting them.
- **Mutations and synchronization.** Observe write state, synchronize
  cached data after success, and optionally wait for related refreshes; report synchronization errors
  separately from business write failures.
- **Invalidation and awaited refresh.** Mark related queries stale,
  refresh enabled observed queries, and wait for per-key outcomes with `InvalidateAndWait`;
  coalesce in-flight invalidations into a bounded follow-up load.
- **Query filters and tags.** Select
  related queries by exact keys, labels, and predicates for invalidation, awaited refresh,
  cancellation, and removal.
- **Optional shared result caching.** Reuse serialized results across
  processes through a separate Redis adapter, with codecs, conditional cache writes, and failure fallback.
- **Cross-instance invalidation.** Invalidate remote keys or
  tags and use `WatchShared` to receive notifications and mark related local queries stale or refresh them.
- **Automatic batch loading.** Combine concurrent different-key reads
  into bulk calls, or submit known keys with `LoadMany`, with per-key results and cancellation.
- **Shared execution budgets.** Bound callback concurrency and FIFO
  queue capacity across queries, mutations, and batches, with explicit overload errors.
- **Query observability and diagnostic events.**
  Inspect cache hits, merged requests, retries, durations, and cleanup; subscribe to per-key load
  causes, sources, and discarded results.

## Install

```sh
go get github.com/Waterkyuu/soroi
```

Import `github.com/Waterkyuu/soroi` as package `soroi`. Requires Go 1.22 or later and has no external dependencies.

Users of `cacheq` should read the [v0.3.1 migration instructions](docs/versioning.en-US.md#migrating-from-cacheq-to-soroi) before upgrading; module paths and the Redis default prefix change.

## Quick start

Save this complete program as `main.go` in a Go module that imports soroi, then run `go run .`. It needs no server or credentials.

```go
package main

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main gives two components the same query without loading the data twice.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()

	var calls atomic.Int32
	load := func(context.Context) (string, error) {
		calls.Add(1)
		return "hello", nil
	}
	queries := []*soroi.QueryHandle[string]{
		soroi.Query(client, "greeting", load),
		soroi.Query(client, "greeting", load),
	}
	for _, query := range queries {
		defer query.Close()
	}
	for i, query := range queries {
		for state := range query.Updates() {
			if state.Err != nil {
				panic(state.Err)
			}
			if state.HasData && !state.Fetching {
				fmt.Printf("component %d: %s\n", i+1, state.Data)
				break
			}
		}
	}
	fmt.Printf("loader calls: %d\n", calls.Load())
}
```

Expected output:

```text
component 1: hello
component 2: hello
loader calls: 1
```

`Query` loads in the background. These two components either join the same active request or reuse its fresh result. `Updates()` delivers the initial and latest states; slow consumers can skip intermediate transitions. Use `Snapshot()` for current state, or `Fetch` to wait for a result without subscribing.

## Use cases

| Scenario | Pair with | Purpose |
| --- | --- | --- |
| Bubble Tea / TUI | `Query` + `Updates()` + `tea.Cmd` | Deliver loading, refresh, and error state to the message loop |
| CLI / background jobs | `Fetch` + `Options.Timeout` | Wait for results, reuse in-process data, and bound load time |
| HTTP handlers | A shared `Client` + `Fetch(r.Context(), ...)` | Merge concurrent same-key requests and respond to cancellation |

After a successful mutation, use `Invalidate` for related queries. HTTP cache keys must include result-affecting parameters and user or tenant scope. See the [query guide](docs/queries.en-US.md) and [invalidation guide](docs/invalidation.en-US.md) for API usage.

## HTTP server example

[The skateboard sale](examples/server/) starts with 100 concurrent stock requests and **one source read**. Two busy read slots make the next uncached SKU return 503. After 10 boards sell out, 100 more requests see zero stock without another read.

```sh
go run ./examples/server
```

[Run the persistent HTTP API](docs/server.en-US.md) to inspect stock, buy one board and check the counters with curl.

## Next.js Go route example

[Fractal lab](examples/next/) sends ten requests to a Next.js `route.go` handler. With a cold cache, soroi shares **one PNG render**. Repeat the batch within a minute to see ten cache hits.

```sh
cd examples/next
pnpm install --frozen-lockfile
pnpm dev
```

[Inspect the route and counters](docs/next.en-US.md). The example uses Go 1.24+, Node.js 24, pnpm 11 and experimental Next.js Go routes.

## MCP server and client example

In [PR Mission Control](examples/mcp/), 40 calls to two MCP tools share **one CI read**. When PR #42 passes, one resource refresh updates 100 local watchers. PR #43 stays untouched.

```sh
cd examples/mcp
go run .
```

[Follow the resource notification](docs/mcp.en-US.md) from the server to each watcher. The example uses Go 1.25+ and runs in memory without credentials.

## Bubble Tea TUI example

[Swarm](examples/tui/) lights up **10,000 independent subscriptions with one load**. Press Space to change the formation, X to cut the feed and X again to reconnect. Press R to race a new formation against a delayed reply.

```sh
cd examples/tui
go run .
```

![Swarm shows 10,000 lights sharing one load and retaining a helix through a simulated outage](assets/soroi-tui-swarm.gif)

[Watch the 17-second recording (MP4)](assets/soroi-tui-swarm.mp4) · [Explore the Bubble Tea commands](docs/tui.en-US.md). Requires Go 1.26+.

## CLI example

[Matchday](examples/cli/) starts 10,000 subscriptions for 100 matches with **one bulk call**. Watch the scores survive a simulated outage and a late goal reach just the 100 viewers following match 42. Run from the repository root with no external services.

```sh
go run ./examples/cli
```

![Rex replay of 10,000 subscriptions sharing one bulk score request and a late goal reaching 100 viewers](assets/soroi-cli-matchday.gif)

[Watch the 12-second Rex recording (MP4)](assets/soroi-cli-matchday.mp4)

## Wails desktop example

[Disk Inspector](examples/wails/) opens five panels with **one directory scan**. Open a second window and add a 100 MB sample file. Both windows update after a single rescan. Choose **Play demo** to watch cache hits, retries and recovery in a Wails v3 app with React 19.

![Disk Inspector showing five panels sharing a scan and retaining the latest report during retries](assets/soroi-wails.gif)

[Watch the 24-second recording (MP4)](assets/soroi-wails.mp4) · [Run the example](docs/wails.en-US.md)

## Performance console

[Run the performance console](benchmarks/console/) to visualize throughput, memory allocations, cache hits, and actual loads over a million-record dataset. The tool requires Go 1.26+.

See the [walkthrough](docs/performance-console.en-US.md) for workload controls, metric contracts, and JSON reports.

```sh
cd benchmarks/console
go run .
```

## Redis examples

[Source and run instructions](examples/redis/) demonstrate shared results, cache failure fallback, remote tags, and cross-instance invalidation notifications. These examples require Go 1.26+ and a local Redis server.

See the [shared cache guide](docs/shared-cache.en-US.md) and [shared invalidation guide](docs/shared-invalidation.en-US.md) for setup, expected output, and API contracts.

## Reproducible benchmarks

### Eight-worker cached operations

The chart compares **main ([`80738c3`](https://github.com/Waterkyuu/soroi/commit/80738c390ab00e51477ba39f9c4874f67833a882))**
with **concurrent-cache-candidates ([`d8fa236`](https://github.com/Waterkyuu/soroi/commit/d8fa236bb62d23cb2bb2dbcbf0e2e5afc6569949))**,
using identical public API workloads. Main keeps its original implementation;
the candidate includes the 64-bucket and subsequent cache optimizations.

| Workload | main | Candidate | Paired cost change | Exploratory 95% interval |
| --- | ---: | ---: | ---: | --- |
| Get | 374.75 | 28.38 | -92.37% | [-92.50%, -92.28%] |
| Set | 305.00 | 36.16 | -88.11% | [-88.35%, -87.23%] |
| Grouped workflow | 3328.00 | 381.30 | -88.59% | [-89.04%, -87.48%] |

Get and Set are in ns/op; the grouped workflow is in ns/workflow. Lower is better.
Values are medians; changes are medians of paired candidate/main ratios and may
differ from dividing the two displayed medians. These are aggregate throughput
costs under eight concurrent workers, not single-request latency or P95/P99.
Each chart panel uses its own scale, starting at zero.

The complete cached workflow performs `Set → Get → Update → Fetch` and checks
the final grouped notification. Eight workers own eight two-key groups, created
before timing, using the same fixed keys in both versions. The cache is populated;
no source loader performs I/O. Get and changing-value Set use disjoint worker key ranges.

Measured on Apple M3 Pro, macOS 14.6, Go 1.27.1, with `GOMAXPROCS=8`, 1,024 cached
keys, capacity limits disabled, and 20 alternating paired runs of 2 seconds per
variant and workload (2026-11-12). The host ran on battery power with desktop apps
active. These three workloads do not establish the regression limit for every
feature or configuration, and macOS results do not establish Linux performance.

[Method, source identities, uncertainty, and raw results](https://github.com/Waterkyuu/soroi-performance-diagnostics/blob/e4519e5537b147c02e19ccffaa37862068a93a9a/experiments/main_candidate_readme/RESULTS.md)
are maintained in the separate diagnostics repository (repository access required).

The [business workload guide](docs/business-benchmarks.en-US.md) measures hot-key
expiration, Redis outages, downstream deadlines, and batch reads. It includes
source calls, P95/P99 latency, success and rejection counts, allocation metrics,
and recorded results with workload conditions.

Compare **no cache, first load, and cache hits** for **100 sequential reads** of the same data in the [benchmark guide](benchmarks/benchmarks.en-US.md). The main table reports total time and actual loader calls; internal cost and concurrency diagnostics are documented separately.

```sh
go test -run '^$' -bench '^BenchmarkCacheBenefit$' -benchmem -count=3 -cpu=1
```

The [concurrent request scenarios](benchmarks/benchmarks.en-US.md#concurrent-request-scenarios) compare cache behavior for shared and distinct keys with 100 reads, GOMAXPROCS=4, and four request goroutines performing 25 reads each.

## Feature guides

Read the [documentation website](https://waterkyuu.github.io/soroi/) in English or Chinese.

| Guide | Coverage |
| --- | --- |
| [Bubble Tea TUI](docs/tui.en-US.md) | Drive 10,000 lights from one shared plan and discard a late reply |
| [MCP server and client](docs/mcp.en-US.md) | Share CI reports across tools and refresh watchers by resource URI |
| [Flash sale inventory API](docs/server.en-US.md) | Merge hot reads, bound concurrent loads and publish remaining stock |
| [HTTP, gRPC, and telemetry](docs/service-integrations.en-US.md) | Runnable HTTP-to-gRPC queries, injected OpenTelemetry tracing, Prometheus metrics, and HTTP error mapping |
| [Queries and conditions](docs/queries.en-US.md) | `Query`, `Queries`, ordered states, optional combination, enablement, refresh, `Fetch`, and HTTP loaders |
| [Infinite queries](docs/infinite-queries.en-US.md) | `InfiniteQuery`, accumulated pages, cursors, loading more, and refreshing the loaded sequence |
| [Query options](docs/query-options.en-US.md) | Shared loading options, reusable typed query definitions, freshness, subscription polling, retries, and timeouts |
| [Query filters](docs/query-filters.en-US.md) | Reusable key and predicate selection for invalidation, awaited refresh, cancellation, and removal |
| [Query tags](docs/query-tags.en-US.md) | Declare related query groups, select by label, and manage registration and retention |
| [Automatic batch loading](docs/batching.en-US.md) | Concurrent-key batching, LoadMany for known keys, query API integration, per-key results, and cancellation |
| [Cache and lifecycle](docs/cache.en-US.md) | Cache operations, options, cleanup, cancellation, removal, closure, and errors |
| [Shared result cache](docs/shared-cache.en-US.md) | Optional Redis caching, codecs, source freshness, per-key invalidation, conditional writes, and failure handling |
| [Shared invalidation and tags](docs/shared-invalidation.en-US.md) | Cross-instance notifications, remote tag generations, watcher lifecycle, connection recovery, and atomic Redis tag layouts |
| [Invalidation & refresh](docs/invalidation.en-US.md) | Single-key, batch, predicate invalidation, awaitable refresh, and bounded follow-up loads |
| [Atomic cache updates](docs/updates.en-US.md) | Conflict-safe typed transformations, immutable values, and explicit retry contracts |
| [Mutations & synchronization](docs/mutations.en-US.md) | Write state, optional refresh waiting, associated invalidation, and separate synchronization errors |
| [Execution budgets](docs/execution.en-US.md) | Shared concurrency limits, bounded FIFO queues, overload handling, and cancellation |
| [Observability](docs/observability.en-US.md) | Cache hits, shared requests, load outcomes and duration, retries, and cleanup statistics |
| [Diagnostic events](docs/events.en-US.md) | Per-key load causes and sources, shared operation IDs, joins, retries, discarded results, and bounded subscriptions |
| [Wails local backend](docs/wails.en-US.md) | Shared folder scans, multi-window updates and failed refreshes |
| [Business workload benchmarks](docs/business-benchmarks.en-US.md) | Reproducible failure and batch scenarios, physical source work, latency populations, success rates, and resource measurements |

Complete integrations live in `examples`; the guides cover API details. Treat cached values as immutable; copy slices and maps before modifying them. Different result types cannot reuse the same key.

## Versioning and upgrades

soroi follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). During `v0`, patch releases preserve compatibility; minor releases may introduce breaking changes with migration notes. From `v1`, breaking public API changes require a new major version. The core library currently supports Go 1.22 and later; example modules may require newer Go versions.

See the [version policy](docs/versioning.en-US.md) for the public API boundary, deprecation policy, Go support, and upgrade guidance. Published version tags are never moved or reused.

## Contributing

See the [contribution guide](CONTRIBUTING.md) for local setup, Go code guidelines,
tests, documentation, and the PR workflow. Bug reports and feature proposals are
welcome through GitHub Issues.

## License

soroi is licensed under the [MIT License](LICENSE).
