# Flash sale inventory API

[简体中文](server.zh-CN.md)

In the [skateboard sale](../examples/server/), 100 shoppers check one SKU and then compete for 10 boards. All 100 reads can share a single result. Each purchase needs a separate decision against the inventory record.

## What this demonstrates

| Action | Observed result | Mechanism |
| --- | --- | --- |
| Check Retro concurrently | 100 requests, 1 source read, 99 joins | A shared `Client` and `Fetch` keyed by SKU |
| Check Runner during the first read | The second SKU takes the second slot | Joined requests use no additional execution slots |
| Check Court while both slots are busy | HTTP 503, then 200 on an explicit retry | `Executor` rejects excess work with `ErrQueueFull` |
| Submit 100 purchases | 10 responses with 201, 90 with 409 | A per-product mutex protects stock in this process |
| Check Retro 100 more times | All return zero without another source read | `Set` publishes the remaining count after each sale |

## Complete example

Use Go 1.22 or later. Run from the repository root without an external database or server.

```sh
go run ./examples/server
```

```text
soroi  /  SKATEBOARD SALE                                 LOCAL HTTP
--------------------------------------------------------------------
RETRO     100 requests   99 merged   1 source read
RUNNER    Second SKU admitted   2/2 slots busy
COURT     HTTP 503   retry 200 after release
CHECKOUT  100 buyers   10 sold   90 declined
RETRO     0 left   100 cache hits   0 extra reads
```

The [replay](../examples/server/replay.go) starts a loopback HTTP server. It holds the first read until 99 callers have joined and holds the second until the third SKU receives 503. Channels control the overlap. These counts describe the controlled workload and cannot predict production throughput.

### Run the API continuously

```sh
go run ./examples/server -port 8080
```

Open [the replay page](http://127.0.0.1:8080/) and select **Play sale**. The server runs the same HTTP workload in an isolated sale, then animates the recorded outcomes over 20 seconds. Pause, jump to a chapter, restart the playback or enter fullscreen. **Run again** collects a new report. Playback leaves the API inventory and counters unchanged.

In another terminal, run the following commands within one minute of startup.

```sh
curl -s http://127.0.0.1:8080/stock/retro
curl -s http://127.0.0.1:8080/stock/retro
curl -s -X POST http://127.0.0.1:8080/buy/retro
curl -s http://127.0.0.1:8080/stock/retro
curl -s http://127.0.0.1:8080/stats
```

The responses are `10`, `10`, `9`, `9`, followed by the counters below. The second and fourth requests hit the cache. This mode reads the in-memory store immediately, so a manual run may have no overlapping loads.

```json
{"active":0,"cache_hits":2,"merged":0,"rejected":0,"source_reads":1}
```

### Batch GraphQL stock reads

Open [GraphQL DataLoader](http://127.0.0.1:8080/graphql.html) and select **Run query**. Six `Board.stock` fields request three distinct SKUs. The page replays the results of one live GraphQL request. The server reports the number of keys and bulk calls in `extensions`.

For a shorter query, restart the server to reset inventory and run the following command.

```sh
curl -s http://127.0.0.1:8080/graphql \
  -H 'Content-Type: application/json' \
  -d '{"query":"{ boards(skus: [\"retro\", \"runner\", \"retro\", \"court\"]) { sku stock } }"}'
```

```json
{
  "data": {
    "boards": [
      {"sku":"retro","stock":10},
      {"sku":"runner","stock":25},
      {"sku":"retro","stock":10},
      {"sku":"court","stock":40}
    ]
  },
  "extensions": {"batches":1,"keys":3}
}
```

The [stock resolver](../examples/server/graphql.go) registers each selected field and defers its result until graphql-go has visited the sibling fields. The first deferred field passes the complete list to [`Batcher.LoadMany`](batching.en-US.md). Both Retro positions receive the same value. Selecting only `sku` skips inventory access. An unknown SKU returns `stock: null` and a GraphQL field error while other rows remain available.

Each HTTP request owns a fresh batcher. It reads the same inventory as checkout, bypassing the REST cache. Each batch of up to 64 distinct keys uses one shared execution slot and adds one to `source_reads`. The example simulates a bulk lookup using in-memory records. A database implementation would issue one set-based query per batch.

## Usage

The following fragments come from the [stock handlers](../examples/server/sale.go). The application creates one client at startup and shares it across all requests.

### Bound source concurrency

`newSale` creates a shared budget. Invalid limits return an error before the server starts. Two distinct loaders can run at once. A third cold key receives an immediate error because there is no queue. This limits concurrent reads, independently of HTTP requests per second.

```go
budget, err := soroi.NewExecutor(soroi.ExecutionOptions{MaxConcurrent: 2, MaxQueued: 0})
if err != nil {
	return nil, fmt.Errorf("configure stock reads: %w", err)
}
client := soroi.NewClient(soroi.Options{Executor: budget, StaleTime: time.Minute})
```

### Share one read per SKU

The GET handler validates the public SKU and resolves its inventory record `p`. The callback returns an integer and runs only when a source read is needed. The caller's request context controls its wait. The example counts actual loader invocations separately from cache misses.

```go
left, err := soroi.Fetch(
	r.Context(),
	s.client,
	sku,
	func(ctx context.Context) (int, error) {
		s.reads.Add(1)
		return load(ctx, p)
	},
)
```

The handler maps `ErrQueueFull` to HTTP 503 with `Retry-After: 1`. The replay client explicitly retries after the other calls finish. Unknown SKUs return 404 before cache lookup.

### Publish remaining stock

The checkout handler locks the product and rejects zero stock with 409. While holding that lock, it updates the cache and in-memory record in the same order for all buyers.

```go
left := p.left - 1
err := soroi.Set(s.client, sku, left)
if err == nil {
	p.left = left
}
```

A successful checkout returns 201 and the new count. If publication fails, the record stays unchanged and checkout returns 503. When `Set` cancels an older read, a still-connected caller can recover the published count through `soroi.Get[int]`.

## Behavior and limitations

- Restarting resets Retro, Runner and Court to 10, 25 and 40 boards. The one-minute freshness window applies to reads. Checkout always checks the authoritative record.
- Each `POST /buy/{sku}` attempts a new purchase. For multiple replicas, enforce stock availability and request idempotency in durable storage. Commit the write there before synchronizing caches.
- See the [HTTP tests](../examples/server/server_test.go), [execution budgets](execution.en-US.md) and [HTTP and gRPC integration](service-integrations.en-US.md).
