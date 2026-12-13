# 快速入门

[English](getting-started.en-US.md)

商品页和购物车都需要显示 Retro 滑板的库存。两个页面各调用一次 `Fetch`，在一分钟的新鲜期内只需读取一次数据源。

## 完整示例

在已引入 `github.com/Waterkyuu/soroi` 的 Go 1.22+ 模块中运行以下 `main.go`。加载函数用固定值模拟库存服务。

```go
package main

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main counts source reads across two views sharing one stock key.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()

	var reads atomic.Int32
	stock := func(context.Context) (int, error) {
		reads.Add(1)
		return 10, nil
	}

	for _, page := range []string{"product", "cart"} {
		n, err := soroi.Fetch(context.Background(), client, "stock:retro", stock)
		if err != nil {
			panic(err)
		}
		fmt.Println(page, n)
	}
	fmt.Println("source reads", reads.Load())
}
```

```text
product 10
cart 10
source reads 1
```

两次 `Fetch` 都返回 10，`source reads 1` 表示只有商品页访问了数据源。购物车在第一次调用返回后才读取，因此这里验证的是缓存命中。

## 客户端初始化与复用

应用启动时创建一个 `Client`，传给两个页面，在应用退出时关闭。每个客户端有自己的本地缓存。如果每次请求都创建客户端，购物车就需要再查一次库存。

## 数据加载函数

`Fetch` 从 `stock` 的返回值推断库存类型为 `int`，返回库存和错误。接入数据库时，将请求的上下文传给 `Fetch`，在 `stock` 内用它收到的上下文执行查询。先检查错误，再使用库存值，零库存也可能是成功结果。

## 查询键与缓存命中

同一客户端用 `stock:retro` 标识这款滑板的库存。一个键只绑定一种结果类型。若库存因店铺或租户而异，将这些标识也放进[查询键](query-filters.zh-CN.md#查询键与租户隔离)。

`StaleTime` **默认为零**。示例显式设置了一分钟，从结果写入时开始计算，读取不会延长它。新鲜期结束后，下一次 `Fetch` 会请求数据，时间到期本身不会触发加载。

## 缓存复用条件

每次只改一处，观察最后一行输出。

| 改动 | 输出 | 原因 |
| --- | --- | --- |
| 把 `time.Minute` 改为 `0 * time.Minute` | `source reads 2` | 默认新鲜期下，第一次加载完成后结果立即变旧。 |
| 把键改为 `"stock:retro:" + page` | `source reads 2` | 两个页面使用不同的键，分别加载相同的库存。 |
| 把返回值改为 `0, nil` | `source reads 1` | 两个页面都能读到有效的零库存。 |

即使新鲜期为零，第二个请求在第一个请求完成前到达时，仍可能[共享同一次加载](queries.zh-CN.md#同键请求合并)。

<a id="查询订阅与批处理"></a>

## 按任务选择 API

| 需要完成的操作 | 使用的 API |
| --- | --- |
| 等待一次查询结果 | [`Fetch`](#完整示例) |
| 只查看本地值或检查新鲜度 | [`Get`、`GetState`](cache.zh-CN.md#本地缓存读写) |
| 页面打开前预热缓存 | [`Prefetch`](query-options.zh-CN.md#条件加载与预取) |
| 购物车持续接收库存变化 | [`Query` 和 `Updates`](queries.zh-CN.md) |
| 已知剩余库存，直接写入本地缓存 | [`Set`](cache.zh-CN.md#本地缓存读写) |
| 根据已有缓存计算新值 | [`Update`](updates.zh-CN.md) |
| 提交业务写入并处理缓存同步失败 | [`Mutation`](mutations.zh-CN.md) |
| 标记数据失效，或等待活跃订阅刷新 | [`Invalidate`、`InvalidateAndWait`](invalidation.zh-CN.md) |
| 将不同商品的读取合成一批 | [`Batcher` 和 `LoadMany`](batching.zh-CN.md) |
| 按游标追加下一页 | [`InfiniteQuery`](infinite-queries.zh-CN.md) |

本页示例也适用于 `v0.3.2`。其他示例若使用 `GetState` 或 `Get` 的两个返回值，请先核对[缓存读取 API 的版本差异](versioning.zh-CN.md#缓存读取-api-迁移)。
