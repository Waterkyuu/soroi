# Product details and GraphQL recommendations

[简体中文](server.zh-CN.md)

A shared link brings shoppers to the same product page. The [Go server](../examples/server/) loads descriptions and specifications once per SKU while the lookup is in flight. Other shoppers can browse different products within the catalog service’s concurrency limit.

## Run the server

Use Go 1.22 or later from the repository root. Local fixtures supply product details and brand names.

```sh
go -C examples/server run . -port 8080
```

Open [Product details](http://127.0.0.1:8080/) and select **Run traffic**. The browser replays measurements from an isolated HTTP workload. The following command runs the same workload once in the terminal. This sample shows one possible result.

```sh
go -C examples/server run .
```

```text
Product details   16 requests   4 catalog reads   6 merged   5 cache hits
Peak sampled      2 active   1 queued   1 HTTP 503 responses
```

The [traffic sample](../examples/server/replay.go) schedules visits 65 ms apart and simulates 500 ms of source latency. Counts vary with scheduling. The sample adds no latency or cache entries to the live API.

## Share product details

On a fresh server, run these requests within one minute. The first visit reads the catalog and the second uses the cached result. Width is measured in inches.

```sh
curl -s http://127.0.0.1:8080/products/retro
curl -s http://127.0.0.1:8080/products/retro
curl -s http://127.0.0.1:8080/stats
```

```json
{"sku":"retro","name":"Retro","description":"A maple deck with a mellow concave for cruising city streets.","width":8.25}
{"sku":"retro","name":"Retro","description":"A maple deck with a mellow concave for cruising city streets.","width":8.25}
{"Reads":1,"Merged":0,"Hits":1,"Active":0,"Queued":0,"Rejected":0}
```

The [product handler](../examples/server/catalog.go) validates the SKU against a lightweight listing index before calling `soroi.Fetch`. Overlapping requests for the same SKU join the active lookup. The handler passes the HTTP request context so a disconnected visitor can stop waiting. The shared client retains fresh results for one minute.

Only public product information belongs under a SKU key. Include market or language in the key if they change the result. Keep personalized discounts and stock checks separate.

## Bound catalog concurrency

The server shares one [executor](execution.en-US.md) across product requests.

```go
budget, err := soroi.NewExecutor(soroi.ExecutionOptions{MaxConcurrent: 2, MaxQueued: 1})
if err != nil {
    return nil, fmt.Errorf("configure catalog budget: %w", err)
}
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute, Executor: budget})
```

| Request | Handler behavior |
| --- | --- |
| Unknown SKU | HTTP 404 before cache lookup |
| Fresh or pending SKU | Return cached data or join the pending read without taking a slot |
| New cold SKU | Start a read if a slot is available, otherwise queue one load |
| Both slots and the queue full | Reject additional cold work with HTTP 503 and `Retry-After: 1` |
| Catalog failure | HTTP 502 |

`GET /stats` reports cumulative catalog calls, joins, hits and rejected loads, plus current active and queued work. One rejected load can affect several callers. The replay counts HTTP 503 responses separately. This budget is local to one process and limits simultaneous loads, independently of request rate.

## Batch brand lookups with GraphQL

Open [GraphQL](http://127.0.0.1:8080/graphql.html) and select **Run query**, or submit a selection directly.

```sh
curl -s http://127.0.0.1:8080/graphql \
  -H 'Content-Type: application/json' \
  -d '{"query":"{ related(sku: \"retro\") { name brand } }"}'
```

```json
{
  "data": {
    "related": [
      {"brand":"Arc","name":"Runner"},
      {"brand":"Field","name":"Court"},
      {"brand":"Arc","name":"Drift"},
      {"brand":"North","name":"Ridge"}
    ]
  },
  "extensions": {"batches":1,"keys":3}
}
```

The [GraphQL resolver](../examples/server/graphql.go) returns related products in display order. Selecting `brand` registers one ID per card. Once graphql-go has visited sibling fields, the first deferred resolver calls [`LoadMany`](batching.en-US.md) with the entire list. The two Arc cards share a lookup. The response reports distinct IDs and actual bulk calls in `extensions`.

The brand directory is a separate data source with a fresh batcher per request. It uses no product read slots. Omitting `brand` skips the directory. A missing brand returns `null` and a field error without losing other cards.
