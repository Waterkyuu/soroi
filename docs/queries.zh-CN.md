# 查询订阅与状态管理

[English](queries.en-US.md)

顾客买走最后一块滑板后，已打开的购物车需要将库存从 1 更新为 0。结账接口已经返回剩余库存，购物车可以直接接收这个值。

## 初始缓存与查询订阅

先用 `Set` 写入已知库存，再让购物车通过 `Query` 订阅同一个键。

```go
client := soroi.NewClient(soroi.Options{})
defer client.Close()
if err := soroi.Set(client, "stock:retro", 1); err != nil {
	panic(err)
}
load := func(context.Context) (int, error) { return 0, nil }
cart := soroi.Query(client, "stock:retro", load, soroi.QueryOptions{Disable: true})
defer cart.Close()
fmt.Println("before", cart.Snapshot().Data)
```

`Query` 立即返回一个订阅句柄。`Disable: true` 让页面只接收变化，暂时不主动加载。`Snapshot()` 同步读取当前状态。页面负责关闭句柄，最后由应用关闭客户端。

## 缓存写入与订阅通知

结账成功后，写入剩余数量。购物车通过 `Updates()` 接收售罄状态。

```go
if err := soroi.Set(client, "stock:retro", 0); err != nil {
	panic(err)
}
for state := range cart.Updates() {
	if state.Err != nil {
		panic(state.Err)
	}
	if state.HasData && state.Data == 0 {
		fmt.Println("after", state.Data)
		break
	}
}
```

```text
before 1
after 0
```

先检查 `HasData`，再读 `Data`。没有数据和库存为零时，Go 的零值都是 0。`Updates()` 传递最新状态，可能跳过中间状态。可以用它绘制界面，订单计数应以业务记录为准。

<details>
<summary>完整示例 · main.go</summary>

```go
package main

import (
	"context"
	"fmt"

	"github.com/Waterkyuu/soroi"
)

// main publishes a sold-out state to a cart without reading the source.
func main() {
	client := soroi.NewClient(soroi.Options{})
	defer client.Close()
	if err := soroi.Set(client, "stock:retro", 1); err != nil {
		panic(err)
	}
	load := func(context.Context) (int, error) { return 0, nil }
	cart := soroi.Query(client, "stock:retro", load, soroi.QueryOptions{Disable: true})
	defer cart.Close()
	fmt.Println("before", cart.Snapshot().Data)

	if err := soroi.Set(client, "stock:retro", 0); err != nil {
		panic(err)
	}
	for state := range cart.Updates() {
		if state.Err != nil {
			panic(state.Err)
		}
		if state.HasData && state.Data == 0 {
			fmt.Println("after", state.Data)
			break
		}
	}
}
```

</details>

## 自动加载与手动刷新

沿用上面的句柄，在用户登录后开启自动加载。示例中的加载函数返回零。`Refetch` 主动请求刷新并等待共享结果，即使关闭了自动加载也能使用。

```go
if err := cart.SetEnabled(true); err != nil {
	panic(err)
}
n, err := cart.Refetch(context.Background())
if err != nil {
	panic(err)
}
fmt.Println(n)
```

首次加载时若状态为 `Pending` 且没有数据，可以显示占位符。`Fetching` 和 `HasData` 同时为真时，保留原来的库存。刷新失败仍有可用数据时，把错误提示显示在库存旁。

## 多查询订阅与结果组合

商品名是 `string`，库存是 `int`。每个键各自绑定类型。在成交后、`main` 返回前加入以下片段。`QueryDefinition` 描述如何加载，此时还没有发起请求。

```go
name, err := soroi.QueryDefinition("name:retro", func(context.Context) (string, error) {
	return "Retro", nil
})
if err != nil {
	panic(err)
}
count, err := soroi.QueryDefinition("stock:retro", load)
if err != nil {
	panic(err)
}
specs := []soroi.QuerySpec{name, count}
```

`Queries(client, specs...)` 返回 `QueriesHandle`。即使库存先返回，快照顺序也与输入一致。若页面只需要一行文字，可用 `QueriesWithCombine` 把状态投影为字符串。

```go
label := soroi.QueriesWithCombine(client, func(s []soroi.Snapshot[any]) string {
	if s[0].Err != nil || s[1].Err != nil {
		return "unavailable"
	}
	if !s[0].HasData || !s[1].HasData {
		return "loading"
	}
	return fmt.Sprint(s[0].Data, " · ", s[1].Data)
}, specs...)
defer label.Close()
for value := range label.Updates() {
	if value != "loading" {
		fmt.Println(value)
		break
	}
}
```

最终标签是 `Retro · 0`。组合函数只负责计算，避免在其中执行 I/O。每个成员独立刷新。要切换到另一组键，关闭旧组合后再创建新的组合。

## 查询快照字段

| 字段 | 含义 |
| --- | --- |
| `Data` | 当前数据；刷新时可能是之前的结果 |
| `HasData` | 是否有可用数据，能区分有效零值和没有数据 |
| `Status` | `Idle`、`Pending`、`Success`、`Error` |
| `Err` | 最近一次请求错误，失败后可以同时保留旧数据 |
| `Stale` | 数据缺失、过期或被标记失效 |
| `Fetching` | 是否正在请求，包括保留旧数据时的后台刷新 |
| `UpdatedAt` | 最近一次安装可用数据的时间 |
| `ExpiresAt` | 绝对新鲜期截止时间；失效时为零时间 |

`Pending` 表示没有旧数据的首次请求正在进行；禁用且没数据时为 `Idle`。`Fetching` 与结果状态分开，所以后台刷新时可以同时是 `Success` 和 `Fetching: true`。数据变旧不会自行启动请求；也不是轮询，时间经过不会自动产生更新通知。

需要定期刷新时，配置正数 `QueryOptions.RefetchInterval`。存在已启用的轮询订阅时持续调度，并复用此状态通道。[订阅轮询](query-options.zh-CN.md#订阅轮询)介绍间隔配置与订阅生命周期规则。

## 同键请求合并

[快速入门](getting-started.zh-CN.md#缓存复用条件)中的购物车在商品页加载完成后才读取库存。下面的独立程序让两个页面在同一次加载期间订阅 `stock:retro`。用通道暂缓返回库存，直到两份订阅都已建立，因此无需依靠网络延迟来复现请求合并。

```go
package main

import (
	"context"
	"fmt"

	"github.com/Waterkyuu/soroi"
)

// main keeps one stock request active until the second view joins it.
func main() {
	client := soroi.NewClient(soroi.Options{})
	defer client.Close()

	release := make(chan struct{})
	stock := func(ctx context.Context) (int, error) {
		select {
		case <-release:
			return 10, nil
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	product := soroi.Query(client, "stock:retro", stock)
	defer product.Close()
	cart := soroi.Query(client, "stock:retro", stock)
	defer cart.Close()
	close(release)

	for state := range cart.Updates() {
		if state.Err != nil {
			panic(state.Err)
		}
		if state.HasData {
			fmt.Println("cart", state.Data)
			break
		}
	}
	stats := client.Stats()
	fmt.Printf("loads=%d hits=%d merged=%d\n", stats.Loads, stats.CacheHits, stats.MergedRequests)
}
```

```text
cart 10
loads=1 hits=0 merged=1
```

购物车加入商品页发起的加载，因此 `MergedRequests` 增加一次。两次订阅时都没有新鲜缓存，`CacheHits` 保持为零。默认的 `StaleTime` 为零，结果返回后再调用 `Fetch` 会重新加载。

若结账时旧请求还在运行，默认的 `Invalidate` 会让该请求的结果变旧。在它结束前调用 `Fetch` 或 `Refetch` 仍可能拿到结账前的库存。若页面必须等到写入后发起的刷新完成，保持订阅启用，调用 [`InvalidateAndWait`](invalidation.zh-CN.md#逐键刷新结果) 并检查每个键的 `Refreshed`。

## 订阅释放与请求取消

页面退出时调用 `cart.Close()` 释放订阅。若页面持续读取 `Updates()`，应由退出事件关闭句柄，避免循环一直等待、无法执行循环后的清理。其他页面仍能继续工作。加入已有请求的调用方可以取消自己的等待。主动发起 `Fetch` 或 `Refetch` 的调用方提供加载上下文，自动加载由客户端持有。把收到的上下文传给数据库或 HTTP 客户端。`client.Cancel(key)` 作用于整个共享加载。

关闭购物车的句柄后，再调用 `cart.Refetch(ctx)` 会返回 `ErrQueryClosed`。重新打开页面时应创建新句柄。

[页面打开时轮询](query-options.zh-CN.md) · [追加下一页](infinite-queries.zh-CN.md)
