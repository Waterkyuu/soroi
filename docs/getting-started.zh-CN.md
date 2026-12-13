# 读两次，只加载一次

[English](getting-started.en-US.md)

顾客从商品页进入购物车，两个页面都要显示 Retro 滑板的库存。在数据源旁放一个计数器。读完两次，它应该是多少？

## 让两个页面共用一个客户端

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
```

核心包的导入路径是 `github.com/Waterkyuu/soroi`，支持 Go 1.22 及以上版本。下面的片段顺序组成同一个 `main` 函数。应用启动时创建客户端，传给两个页面，退出时由创建者关闭。如果每次请求都新建客户端，两个页面看到的都会是空缓存。

## 把计数器放在加载函数里

```go
var reads atomic.Int32
stock := func(context.Context) (int, error) {
	reads.Add(1)
	return 10, nil
}
```

定义 `stock` 时还没有读取库存。它的返回类型告诉 soroi 这条查询会产生一个 `int`。接入数据库时，把查询写在这里，并传递收到的上下文。

## 用同一个键读两次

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

## 每次只改一处

| 改动 | 能观察到什么 |
| --- | --- |
| 把 `StaleTime` 改为零 | 两次顺序读取会加载两次。时间上重叠的请求仍能共享一次加载。 |
| 购物车改用 `stock:runner` | 另一款商品有自己的缓存。若库存按店铺或租户区分，也要把它们放入键中。 |
| 返回 `0, nil` | 两页都显示售罄。零是有效库存。 |

## 如果购物车一直开着

`Fetch` 只回答这一次。如果购物车要随库存变化而更新，可以[订阅库存](queries.zh-CN.md)。结账后已经知道剩余数量时，[直接写入新值](cache.zh-CN.md)。一页有多款商品时，[合并不同键的读取](batching.zh-CN.md)。
