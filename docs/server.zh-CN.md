# 商品详情与 GraphQL 商品推荐

[English](server.en-US.md)

用户通过分享链接打开同一款滑板的详情页。[Go 服务](../examples/server/)按 SKU 合并同时到达的请求，商品介绍和规格只需读取一次。其他用户浏览不同商品时，服务端会限制同时访问商品目录的请求数。

## 启动服务

使用 Go 1.22 或更高版本，在仓库根目录运行。示例从本地数据源读取商品详情和品牌名称。

```sh
go -C examples/server run . -port 8080
```

打开[商品详情演示](http://127.0.0.1:8080/)，点击 **Run traffic**。浏览器回放独立 HTTP 服务采集的指标。也可以在终端运行一次相同的流量示例。以下是一次运行的结果。

```sh
go -C examples/server run .
```

```text
Product details   16 requests   4 catalog reads   6 merged   5 cache hits
Peak sampled      2 active   1 queued   1 HTTP 503 responses
```

[流量示例](../examples/server/replay.go)每隔 65 毫秒发起一次访问，模拟 500 毫秒的回源延迟。实际计数随调度变化。该延迟和缓存仅用于回放，常驻 API 独立运行。

## 共享商品详情

在刚启动的服务上，于一分钟内执行以下命令。首次访问读取商品目录，第二次直接命中缓存。滑板宽度的单位为英寸。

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

[商品详情处理器](../examples/server/catalog.go)先在商品索引中校验 SKU，再调用 `soroi.Fetch`。如果同一 SKU 已经在加载，后续请求会加入这次读取。处理器传入 HTTP 请求的上下文，用户断开连接后可以停止等待。共享客户端将结果保鲜一分钟。

单独使用 SKU 作为键时，只能缓存所有人共享的商品信息。如果市场或语言会影响结果，应将它们加入查询键。个性化折扣和库存校验需要单独处理。

## 控制商品目录的回源并发

所有商品详情请求共用一个[执行器](execution.zh-CN.md)。

```go
budget, err := soroi.NewExecutor(soroi.ExecutionOptions{MaxConcurrent: 2, MaxQueued: 1})
if err != nil {
    return nil, fmt.Errorf("configure catalog budget: %w", err)
}
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute, Executor: budget})
```

| 请求 | 服务端行为 |
| --- | --- |
| SKU 不存在 | 查询缓存前返回 HTTP 404 |
| 缓存新鲜或已有加载 | 复用结果或加入现有读取，不占用额外名额 |
| 新 SKU 需要回源 | 有空位就开始读取，否则允许一个加载排队 |
| 两个并发名额和队列都已满 | 新增的回源请求收到 HTTP 503 和 `Retry-After: 1` |
| 商品目录读取失败 | 返回 HTTP 502 |

`GET /stats` 返回累计回源、合并、缓存命中和被拒绝的加载次数，以及当前执行中和排队中的加载数。一次加载被拒绝可能影响多个调用方，因此回放单独统计 HTTP 503 响应数。并发限制在单个进程内生效，不限制每秒请求数。

## 用 GraphQL 批量读取品牌

打开 [GraphQL 演示](http://127.0.0.1:8080/graphql.html)，点击 **Run query**，或直接发送以下请求。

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

[GraphQL 解析器](../examples/server/graphql.go)按展示顺序返回推荐商品。选择 `brand` 时，每张卡片登记一个品牌 ID。graphql-go 遍历完同级字段后，第一个延迟求值的解析器把完整列表交给 [`LoadMany`](batching.zh-CN.md)。两款 Arc 滑板共用一次品牌查询。`extensions` 返回去重后的 ID 数量和实际批量回调次数。

品牌目录是独立数据源。每个请求独享一个批处理器，不占用商品详情的回源名额。不选择 `brand` 时会跳过品牌查询。品牌缺失时，对应字段返回 `null` 和字段错误，其余卡片仍可正常显示。
