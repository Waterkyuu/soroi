# Skateboard sale over HTTP

100 shoppers check the same skateboard. One stock read reaches the store. At checkout, every purchase is processed separately.

## What this demonstrates

| Action | Observed result | Mechanism |
| --- | --- | --- |
| Request Retro stock 100 times concurrently | 1 source read, 99 joins | One shared client and `soroi.Fetch` keyed by SKU |
| Check Runner while Retro loads | Both reads fit in two slots | Joiners share the first slot |
| Check Court while both slots are busy | HTTP 503, then 200 on an explicit retry | `Executor` rejects excess reads with `ErrQueueFull` |
| Send 100 purchases for 10 boards | 10 created, 90 sold out | A per-product lock protects inventory |
| Check Retro another 100 times | All return zero, 100 cache hits, no new reads | Each successful checkout publishes the remaining count with `soroi.Set` |

## Replay

Run from the repository root with Go 1.22 or later. No external services are required.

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

[The replay](replay.go) starts a loopback HTTP server and pauses two source reads with channels to make contention reproducible. The numbers describe this controlled workload. They do not measure throughput.

## Try the same handlers

```sh
go run ./examples/server -port 8080
```

In a second terminal, run these requests within one minute of each other.

```sh
curl -s http://127.0.0.1:8080/stock/retro
curl -s http://127.0.0.1:8080/stock/retro
curl -s -X POST http://127.0.0.1:8080/buy/retro
curl -s http://127.0.0.1:8080/stock/retro
curl -s http://127.0.0.1:8080/stats
```

The counts are `10`, `10`, `9`, `9`. The stats show one source read and two hits. The live server uses the same [stock and checkout handlers](sale.go) without pausing the source. Restart to reset the three products.

This is a single-process example. Every `POST /buy/{sku}` attempts a separate purchase. A deployed service needs durable conditional stock updates and idempotency for retries. The read budget limits simultaneous source calls, independently of request rate.

## GraphQL DataLoader

With the server running on port 8080, open [GraphQL DataLoader](http://127.0.0.1:8080/graphql.html) and select **Run query**. Six stock fields share one bulk lookup for three distinct SKUs. The [resolver](graphql.go) uses a request-scoped `soroi.Batcher` and `LoadMany` to return each result in its original position.

![Six stock fields share one batch](../../assets/soroi-server-graphql.gif)

[Watch the MP4 recording](../../assets/soroi-server-graphql.mp4)

Try a shorter query against the same inventory.

```sh
curl -s http://127.0.0.1:8080/graphql \
  -H 'Content-Type: application/json' \
  -d '{"query":"{ boards(skus: [\"retro\", \"runner\", \"retro\", \"court\"]) { sku stock } }"}'
```

The result includes four rows and `"extensions":{"batches":1,"keys":3}`. The two Retro rows have the same count. A purchase changes both values on the next request. The [HTTP tests](graphql_test.go) also cover missing SKUs and queries that omit stock.

[English guide](../../docs/server.en-US.md) · [简体中文](../../docs/server.zh-CN.md) · [Tests](server_test.go)
