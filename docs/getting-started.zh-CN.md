# 快速入门

[English](getting-started.en-US.md)

商品页和购物车都需要显示 Retro 滑板的库存。两个页面各调用一次 `Fetch`，在一分钟的新鲜期内只需读取一次数据源。

## 客户端初始化与复用

应用启动时创建一个 `Client`，传给商品页和购物车。两个页面通过同一个客户端共享缓存。

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
```

核心包的导入路径是 `github.com/Waterkyuu/soroi`，支持 Go 1.22 及以上版本。本节的代码片段依次放在同一个 `main` 函数中。应用退出时由创建者关闭客户端。如果每次请求都新建客户端，两个页面看到的都会是空缓存。

## 数据加载函数

将计数器放在加载函数中，可以区分页面读取次数和实际访问数据源的次数。

```go
var reads atomic.Int32
stock := func(context.Context) (int, error) {
	reads.Add(1)
	return 10, nil
}
```

定义 `stock` 时还没有读取库存。它的返回类型告诉 soroi 这条查询会产生一个 `int`。接入数据库时，把查询写在这里，并传递收到的上下文。

## 查询键与缓存命中

两个页面使用相同的键 `stock:retro`。每次调用都能取得库存，但只有缓存无法提供新鲜数据时才需要加载。

```go
for _, page := range []string{"product", "cart"} {
	n, err := soroi.Fetch(context.Background(), client, "stock:retro", stock)
	if err != nil {
		panic(err)
	}
	fmt.Println(page, n)
}
fmt.Println("source reads", reads.Load())
```

```text
product 10
cart 10
source reads 1
```

第一次 `Fetch` 等待加载完成。购物车在 `StaleTime` 指定的一分钟内读取，直接拿到已保存的 10。这一分钟从写入结果开始算，读取不会延长它。

<details>
<summary>完整示例 · main.go</summary>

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

</details>

## 缓存复用条件

每次只修改示例中的一个条件，观察返回值和加载次数的变化。

| 改动 | 能观察到什么 |
| --- | --- |
| 把 `StaleTime` 改为零 | 两次顺序读取会加载两次。时间上重叠的请求仍能共享一次加载。 |
| 购物车改用 `stock:runner` | 另一款商品有自己的缓存。若库存按店铺或租户区分，也要把它们放入键中。 |
| 返回 `0, nil` | 两页都显示售罄。零是有效库存。 |

## 查询订阅与批处理

`Fetch` 只回答这一次。如果购物车要随库存变化而更新，可以[订阅库存](queries.zh-CN.md)。结账后已经知道剩余数量时，[直接写入新值](cache.zh-CN.md)。一页有多款商品时，[合并不同键的读取](batching.zh-CN.md)。
