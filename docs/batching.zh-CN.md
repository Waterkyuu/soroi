# 自动批处理与批量加载

[English](batching.en-US.md)

商品网格按 `43, 42, 43, 99` 的顺序展示商品。后端每次最多接收两个不同的 ID，99 号商品不存在。页面仍需要按原顺序拿到四行结果。

## 批量加载器与逐键结果

批量接口接收去重后的商品 ID。回调为每个 ID 分别记录商品信息或错误。

```go
var calls atomic.Int32
products, err := soroi.NewBatcher(
	context.Background(),
	func(_ context.Context, ids []int) (map[int]soroi.BatchResult[string], error) {
		calls.Add(1)
		results := make(map[int]soroi.BatchResult[string], len(ids))
		for _, id := range ids {
			if id == 99 {
				results[id] = soroi.BatchResult[string]{Err: errors.New("product not found")}
				continue
			}
			results[id] = soroi.BatchResult[string]{Data: fmt.Sprintf("product %d", id)}
		}
		return results, nil
	},
	soroi.BatchOptions{Wait: time.Hour, MaxBatchSize: 2},
)
if err != nil {
	panic(err)
}
defer products.Close()
```

`NewBatcher` 从回调推断键是整数、结果是字符串。创建收集器时不会访问数据源。回调用映射返回数据，后端按什么顺序返回都可以。商品不存在时给这个 ID 填写 `Err`。如果直接返回回调级别的错误，整批都会失败。

## 批量请求与结果顺序

`LoadMany` 接收商品网格中的全部 ID，包括重复的 43。返回切片中的每个位置都与输入对应。

```go
ids := []int{43, 42, 43, 99}
results := products.LoadMany(context.Background(), ids)
for index, result := range results {
	if result.Err != nil {
		fmt.Printf("%d: %v\n", ids[index], result.Err)
		continue
	}
	fmt.Printf("%d: %s\n", ids[index], result.Data)
}
fmt.Printf("bulk calls: %d\n", calls.Load())
```

```text
43: product 43
42: product 42
43: product 43
99: product not found
bulk calls: 2
```

两个 43 共享一次查询。`LoadMany` 将三个不同的键拆成两批，最后不足一批也会立即提交。这里故意把 `Wait` 设成一小时，便于看出它没有等待窗口结束。独立的 `Load` 调用应使用较短的收集窗口。

[GraphQL DataLoader 示例](../examples/server/)在同一次请求中收集 6 个库存字段，再调用一次 `LoadMany`。批量回调只收到 3 个不同的 SKU，返回的 6 个库存值与输入顺序一致。

<details>
<summary>完整示例 · main.go</summary>

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main loads known product IDs and prints outcomes in input order.
func main() {
	var calls atomic.Int32
	products, err := soroi.NewBatcher(
		context.Background(),
		func(_ context.Context, ids []int) (map[int]soroi.BatchResult[string], error) {
			calls.Add(1)
			results := make(map[int]soroi.BatchResult[string], len(ids))
			for _, id := range ids {
				if id == 99 {
					results[id] = soroi.BatchResult[string]{Err: errors.New("product not found")}
					continue
				}
				results[id] = soroi.BatchResult[string]{Data: fmt.Sprintf("product %d", id)}
			}
			return results, nil
		},
		soroi.BatchOptions{Wait: time.Hour, MaxBatchSize: 2},
	)
	if err != nil {
		panic(err)
	}
	defer products.Close()

	ids := []int{43, 42, 43, 99}
	results := products.LoadMany(context.Background(), ids)
	for index, result := range results {
		if result.Err != nil {
			fmt.Printf("%d: %v\n", ids[index], result.Err)
			continue
		}
		fmt.Printf("%d: %s\n", ids[index], result.Data)
	}
	fmt.Printf("bulk calls: %d\n", calls.Load())
}
```

</details>

## 独立查询的自动批处理

两张卡片分别请求 42 和 43，彼此不知道对方的存在。下面是另一个示例，先创建共享客户端和一个会打印实际请求 ID 的批处理器。

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
var calls atomic.Int32
products, err := soroi.NewBatcher(
	context.Background(),
	func(_ context.Context, ids []int) (map[int]soroi.BatchResult[string], error) {
		calls.Add(1)
		sort.Ints(ids)
		fmt.Printf("bulk load: %v\n", ids)
		results := make(map[int]soroi.BatchResult[string], len(ids))
		for _, id := range ids {
			results[id] = soroi.BatchResult[string]{Data: fmt.Sprintf("product %d", id)}
		}
		return results, nil
	},
	soroi.BatchOptions{Wait: time.Hour, MaxBatchSize: 2},
)
if err != nil {
	panic(err)
}
defer products.Close()
```

```go
first := soroi.Query(client, "product:42", products.Fetcher(42))
defer first.Close()
second := soroi.Query(client, "product:43", products.Fetcher(43))
defer second.Close()
```

`Fetcher(42)` 将单个键适配为查询加载函数。先建立两个订阅再等待结果。若两次阻塞读取顺序执行，它们无法在同一窗口相遇。之后再次 `Fetch` 42 时，甚至可以跳过批处理器。

```text
bulk load: [42 43]
product 42
product 43
cached: product 42; bulk calls: 1
```

<details>
<summary>完整示例 · main.go</summary>

```go
package main

import (
	"context"
	"fmt"
	"sort"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main groups different query keys and reuses their individually cached results.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	var calls atomic.Int32
	products, err := soroi.NewBatcher(
		context.Background(),
		func(_ context.Context, ids []int) (map[int]soroi.BatchResult[string], error) {
			calls.Add(1)
			sort.Ints(ids)
			fmt.Printf("bulk load: %v\n", ids)
			results := make(map[int]soroi.BatchResult[string], len(ids))
			for _, id := range ids {
				results[id] = soroi.BatchResult[string]{Data: fmt.Sprintf("product %d", id)}
			}
			return results, nil
		},
		soroi.BatchOptions{Wait: time.Hour, MaxBatchSize: 2},
	)
	if err != nil {
		panic(err)
	}
	defer products.Close()

	first := soroi.Query(client, "product:42", products.Fetcher(42))
	defer first.Close()
	second := soroi.Query(client, "product:43", products.Fetcher(43))
	defer second.Close()
	for _, handle := range []*soroi.QueryHandle[string]{first, second} {
		for state := range handle.Updates() {
			if state.Err != nil {
				panic(state.Err)
			}
			if state.HasData && !state.Fetching {
				fmt.Println(state.Data)
				break
			}
		}
	}
	value, err := soroi.Fetch(context.Background(), client, "product:42", products.Fetcher(42))
	if err != nil {
		panic(err)
	}
	fmt.Printf("cached: %s; bulk calls: %d\n", value, calls.Load())
}
```

</details>

## 收集窗口与批次容量

100 毫秒的查询若用满 5 毫秒收集窗口，剩下最多 95 毫秒。后端限制批量接口并发时，把 `Executor` 放在批量回调这一层。不同权限范围不能仅凭相同的商品 ID 共享结果。

| API | 说明 |
| --- | --- |
| `NewBatcher(ctx, load, options)` | 创建批量加载器；`ctx` 管理其生命周期，`load` 为业务批量函数 |
| `Load(ctx, key)` | 加入或创建该 key 的加载，并等待对应结果 |
| `LoadMany(ctx, keys)` | 登记已知 key，立即执行排队工作，按输入顺序返回逐位置结果 |
| `Fetcher(key)` | 返回供现有查询 API 调用的加载函数，不立即执行 |
| `Close()` | 关闭加载器，释放等待者并取消执行中的批次；可重复调用 |

| `BatchOptions` 字段 | 默认值或约束 | 说明 |
| --- | --- | --- |
| `Wait` | 零值为 0，不能为负数 | 从空窗口收到首个唯一 key 起计时；0 表示不主动增加收集延迟 |
| `MaxBatchSize` | 必须大于 0，无默认值 | 单批唯一 key 的数量上限，达到上限立即执行 |
| `Executor` | 默认 nil | 可选的共享预算，限制活动和排队的批量回调 |

## 缺失结果与请求取消

结果映射中缺少一个 ID 会产生 `ErrBatchResultMissing`。这意味着回调漏填了结果，与示例中 99 号商品明确返回的业务错误不同。取消一个等待者时，服务其他行的批次仍可继续。

## 错误处理

| 条件 | 错误或结果 |
| --- | --- |
| 批量函数为 nil | `ErrNoFetcher` |
| `Wait` 为负数或 `MaxBatchSize` 非正数 | `ErrInvalidBatchOptions` |
| 构造时父 context 已取消 | 父 context 的错误 |
| key 为 nil、运行时不可比较或不与自身相等，例如 NaN | `ErrInvalidKey` |
| 成功响应缺少请求 key | 包装后的 `ErrBatchResultMissing` |
| 调用者取消或截止时间到达 | `context.Canceled` 或 `context.DeadlineExceeded` |
| 加载器已显式关闭 | `ErrBatcherClosed` |
| 执行预算和队列均已满 | 被拒绝批次的每个键收到 `ErrQueueFull` |
| 批量函数或某个条目返回业务错误 | 对应业务错误 |

通过 `errors.Is` 判断库错误和业务错误。传入单对象函数而非 `BatchFunc` 时，Go 在编译期报告类型不匹配；运行时不会自动改用单对象接口。

## 批量加载器的生命周期

构造函数的 context 决定批量回调的上下文值、截止时间和取消。单个调用者的 context 只控制自己的等待，不将其上下文值或截止时间传入共享回调。

- 一个调用者取消，不影响其他调用者；排队 key 的所有等待者退出后，该 key 被移出收集窗口。
- 执行中批次的所有 key 都失去等待者时，批次回调被取消。
- `Close()` 使等待者收到 `ErrBatcherClosed`，并取消执行中的回调，但不等待忽略取消信号的函数退出。
- 父 context 取消时，等待者收到父 context 的错误。
- 批次被放弃或关闭后返回的结果被丢弃。

按数据源和权限范围分别创建加载器。Client key 和批量 key 应包含影响结果的身份及查询参数，不能依赖某个调用者的私有 context。共享返回数据应视为不可变。

## 批处理与缓存策略

缓存新鲜度、重试和每个 key 的加载超时由 Client 管理。收集窗口等待计入该 key 的超时；失败 key 可进入后续批次重试，成功 key 不会因此重新加载。

`ErrBatcherClosed` 对 Client 加载是终止错误，包括包装后的错误。关闭批量器后，受影响的加载会结束，不会继续重试、等待退避或调用 `RetryIf`。后续后端请求需要使用新批量器；重试已关闭的调度器无法恢复。

失效操作可以让多个被订阅的 key 通过同一加载器刷新。失效一个 key 不会连带失效同批其他 key。`Set`、`Remove` 和取消继续保护缓存，避免迟到结果覆盖新状态。

`Stats()` 和[诊断事件](events.zh-CN.md)统计逐 key 加载，不代表批量回调或数据库调用次数；需要记录实际批量次数时，在业务回调中计数。

`ErrQueueFull` 同样是当前 Client 加载的终止错误，包括包装后的错误，不调用 `RetryIf`。批次准入失败时不执行批量回调。

Client 与 Batcher 共用 Executor 时，为批量查询传入 `QueryOptions{DisableExecutor: true}`。普通查询保留 Client 预算，批量回调获取 Batcher 预算。没有此覆盖配置时，持有同一预算的外层回调会在收集批次之前收到 `ErrExecutionReentry`，Client 不重试该错误。context 传递要求见[执行并发预算](execution.zh-CN.md)。

[限制数据源并发](execution.zh-CN.md)
