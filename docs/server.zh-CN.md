# 秒杀库存 API

[English](server.en-US.md)

在[限量滑板开售示例](../examples/server/)中，100 位顾客先查同一款滑板的库存，再抢购 10 块滑板。100 次查询可以共享一份结果，每次购买都需要根据库存记录独立判断。

## 这个示例展示了什么

| 操作 | 实测结果 | 对应机制 |
| --- | --- | --- |
| 同时查询 Retro | 100 个请求只回源 1 次，另外 99 个加入同一次加载 | 跨请求共享 `Client`，按 SKU 调用 `Fetch` |
| 第一次读取期间查询 Runner | 第二款滑板占用第二个名额 | 加入已有加载的请求不额外占用执行名额 |
| 两个名额占满时查询 Court | 返回 HTTP 503，主动重试后返回 200 | `Executor` 通过 `ErrQueueFull` 拒绝超出预算的加载 |
| 提交 100 次购买 | 10 次返回 201，90 次返回 409 | 应用按商品加锁，保护进程内库存 |
| 售罄后再查 100 次 Retro | 全部返回 0，未增加回源次数 | 每次成交都用 `Set` 发布剩余库存 |

## 完整示例

使用 Go 1.22 或更高版本，在仓库根目录运行。无需外部数据库或服务。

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

[回放程序](../examples/server/replay.go) 启动本机 HTTP 服务。第一次读取会等待其余 99 个请求加入，第二次读取会等待第三款滑板收到 503。程序用通道控制请求重叠的时机。这些数字描述可复现的操作过程，不能用于预测生产环境吞吐量。

### 常驻运行 API

```sh
go run ./examples/server -port 8080
```

打开[本地演示页面](http://127.0.0.1:8080/)，点击 **Play sale**。服务端在独立的库存实例中执行相同的 HTTP 请求，然后用 20 秒分步展示实测结果。可以暂停、跳转章节、重新播放或切换全屏。点击 **Run again** 会重新测量。演示不会改变下方 API 的库存和计数。

在另一个终端中，于启动后一分钟内执行以下命令。

```sh
curl -s http://127.0.0.1:8080/stock/retro
curl -s http://127.0.0.1:8080/stock/retro
curl -s -X POST http://127.0.0.1:8080/buy/retro
curl -s http://127.0.0.1:8080/stock/retro
curl -s http://127.0.0.1:8080/stats
```

前四次依次返回 `10`、`10`、`9`、`9`。第二次和第四次命中缓存。最后一次返回以下计数。常驻模式立即读取内存库存，手动请求可能没有重叠。

```json
{"active":0,"cache_hits":2,"merged":0,"rejected":0,"source_reads":1}
```

### GraphQL 批量读取库存

打开 [GraphQL DataLoader](http://127.0.0.1:8080/graphql.html)，点击 **Run query**。6 个 `Board.stock` 字段对应 3 个不同的 SKU。页面回放一次实际 GraphQL 请求的结果，服务端通过 `extensions` 返回去重后的键数和批量回调次数。

也可以重启服务重置库存，再运行以下较短的查询。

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

[库存解析器](../examples/server/graphql.go) 登记选中的库存字段，等 graphql-go 遍历完同级字段后再求值。第一个延迟求值的字段把完整列表交给 [`Batcher.LoadMany`](batching.zh-CN.md)。两处 Retro 都能在原来的位置取得同一份结果。只选择 `sku` 时无需读取库存。未知 SKU 的 `stock` 返回 `null`，同时产生一条 GraphQL 字段错误，其他行仍然可用。

每个 HTTP 请求独享一个批处理器，直接读取购买接口使用的库存记录，跳过 REST 缓存。每批最多包含 64 个不同的键，占用一个共享执行名额，并使 `source_reads` 增加 1。示例使用内存记录模拟批量读取。接入数据库时，可在每次批量回调中用一条查询取回该批的所有记录。

## 使用方式

以下片段来自[库存处理器](../examples/server/sale.go)。应用在启动时创建一个客户端，所有请求共享该客户端。

### 限制回源并发

`newSale` 创建共享执行预算。配置无效时，服务会在启动前返回错误。最多允许两个加载函数同时执行，等待队列长度为零，第三个需要回源的键会立即收到错误。这里限制的是并发读取数，每秒 HTTP 请求数没有设限。

```go
budget, err := soroi.NewExecutor(soroi.ExecutionOptions{MaxConcurrent: 2, MaxQueued: 0})
if err != nil {
	return nil, fmt.Errorf("configure stock reads: %w", err)
}
client := soroi.NewClient(soroi.Options{Executor: budget, StaleTime: time.Minute})
```

### 按 SKU 合并查询

GET 处理器先校验公开的 SKU，找到对应的库存记录 `p`。回调返回整数，只在需要回源时执行。请求上下文控制调用方的等待时间。示例单独统计实际执行的加载次数，以区分缓存未命中和真正的回源。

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

处理器将 `ErrQueueFull` 映射为 HTTP 503，并返回 `Retry-After: 1`。其他请求完成后，回放客户端主动重试。未知 SKU 在进入缓存前返回 404。

### 发布剩余库存

购买处理器对单款商品加锁，库存为零时返回 409。持锁期间按以下顺序更新缓存与内存库存，保证并发购买时的发布顺序。

```go
left := p.left - 1
err := soroi.Set(s.client, sku, left)
if err == nil {
	p.left = left
}
```

成功购买返回 201 和剩余库存。发布失败时，库存记录保持不变，购买返回 503。如果 `Set` 取消了较早的读取，仍在等待的调用方可用 `soroi.Get[int]` 读取刚发布的库存。

## 行为与限制

- 重启后 Retro、Runner、Court 的库存分别重置为 10、25、40 块。查询的新鲜期为一分钟，购买始终检查实际库存记录。
- 每次 `POST /buy/{sku}` 都会尝试购买一块滑板。多实例部署需要在持久化存储中保证库存扣减条件和请求幂等，提交成功后再同步缓存。
- 参见 [HTTP 测试](../examples/server/server_test.go)、[执行并发预算](execution.zh-CN.md)和 [HTTP 与 gRPC 接入](service-integrations.zh-CN.md)。
