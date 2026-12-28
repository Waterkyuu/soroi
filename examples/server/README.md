# Product catalog server

Visitors follow a shared link to the Retro skateboard while other shoppers browse the catalog. The Go server shares public product details by SKU and limits concurrent catalog calls. The recommendation panel resolves brand names in one GraphQL batch.

Run from the repository root with Go 1.22 or later. The product and brand sources use local data.

```sh
go -C examples/server run . -port 8080
```

## Product details and concurrency

Open [Product details](http://127.0.0.1:8080/) and select **Run traffic**. The [replay](replay.go) makes overlapping HTTP requests to a fresh instance of the [product API](catalog.go). Only this run adds 500 ms of catalog latency. The browser plays back sampled counters at a slower pace.

![Product traffic, shared reads and bounded concurrency](../../assets/soroi-server.gif)

[Watch the product API recording](../../assets/soroi-server.mp4)

On a fresh live server, request the same product twice within a minute. The second request hits the cache. The replay uses a separate cache.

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

The executor admits two concurrent product loads and queues one. Further distinct cold loads receive HTTP 503 with `Retry-After: 1`. A cache hit or a caller joining a pending load needs no extra slot.

## GraphQL recommendations

Open [GraphQL](http://127.0.0.1:8080/graphql.html) and select **Run query**. The [brand resolvers](graphql.go) use a request-scoped `Batcher.LoadMany`. Runner and Drift share one brand ID.

![Four product cards share one brand directory lookup](../../assets/soroi-server-graphql.gif)

[Watch the GraphQL recording](../../assets/soroi-server-graphql.mp4)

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

[English guide](../../docs/server.en-US.md) · [简体中文](../../docs/server.zh-CN.md) · [Product tests](catalog_test.go) · [GraphQL tests](graphql_test.go)
