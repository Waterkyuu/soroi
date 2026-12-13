# 后端只剩一个连接时怎么办

[English](execution.en-US.md)

商品 42 正在加载，连接尚未释放，商品 43 的请求就到了。让第二个请求立即返回，观察它为什么没有进入数据库。

## 只留一个执行名额

```go
budget, err := soroi.NewExecutor(soroi.ExecutionOptions{
	MaxConcurrent: 1,
	MaxQueued:     0,
})
if err != nil {
	panic(err)
}
client := soroi.NewClient(soroi.Options{
	Executor:  budget,
	StaleTime: time.Minute,
})
defer client.Close()
```

`NewExecutor` 在请求开始前校验上限。访问同一个受限后端的客户端要传入同一个对象。分别创建两个执行器，就会有两份互相独立的额度。

## 让第一笔读取保持进行中

```go
started := make(chan struct{})
release := make(chan struct{})
loadFirst := func(ctx context.Context) (string, error) {
	close(started)
	select {
	case <-release:
		return "product 42", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
first := soroi.Query(client, "product:42", loadFirst)
defer first.Close()
<-started
```

`started` 表示回调确实拿到了执行名额。`release` 模拟数据库响应。用通道控制先后顺序，无需猜测一条查询要耗时多久。

## 换一个键再请求

```go
_, err = soroi.Fetch(
	context.Background(),
	client,
	"product:43",
	func(context.Context) (string, error) { return "product 43", nil },
)
fmt.Println("second rejected:", errors.Is(err, soroi.ErrQueueFull))
fmt.Println("active:", budget.Stats().Active)
```

若再查 42，会加入已有加载。不同的键需要独立名额。`MaxQueued: 0` 时无法排队，立即返回 `ErrQueueFull`。HTTP 处理函数可以把它映射为 503。库不会自动重试这次拒绝。

## 释放名额，再看计数器

```go
close(release)
value, err := soroi.Fetch(context.Background(), client, "product:42", loadFirst)
if err != nil {
	panic(err)
}
fmt.Println("first:", value)
stats := budget.Stats()
fmt.Printf("finished: active=%d queued=%d rejected=%d\n", stats.Active, stats.Queued, stats.Rejected)
```

```text
second rejected: true
active: 1
first: product 42
finished: active=0 queued=0 rejected=1
```

<details>
<summary>完整示例 · main.go</summary>

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main rejects a second product load while the only execution slot is occupied.
func main() {
	budget, err := soroi.NewExecutor(soroi.ExecutionOptions{
		MaxConcurrent: 1,
		MaxQueued:     0,
	})
	if err != nil {
		panic(err)
	}
	client := soroi.NewClient(soroi.Options{
		Executor:  budget,
		StaleTime: time.Minute,
	})
	defer client.Close()

	started := make(chan struct{})
	release := make(chan struct{})
	loadFirst := func(ctx context.Context) (string, error) {
		close(started)
		select {
		case <-release:
			return "product 42", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	first := soroi.Query(client, "product:42", loadFirst)
	defer first.Close()
	<-started

	_, err = soroi.Fetch(
		context.Background(),
		client,
		"product:43",
		func(context.Context) (string, error) { return "product 43", nil },
	)
	fmt.Println("second rejected:", errors.Is(err, soroi.ErrQueueFull))
	fmt.Println("active:", budget.Stats().Active)

	close(release)
	value, err := soroi.Fetch(context.Background(), client, "product:42", loadFirst)
	if err != nil {
		panic(err)
	}
	fmt.Println("first:", value)
	stats := budget.Stats()
	fmt.Printf("finished: active=%d queued=%d rejected=%d\n", stats.Active, stats.Queued, stats.Rejected)
}
```

</details>

## 限制应该放在哪一层

限制应放在实际访问受限服务的位置。十个键合成一次请求时，给 `BatchOptions.Executor` 配置执行器。若客户端也使用了它，在批处理查询上设置 `QueryOptions{DisableExecutor: true}`，让键先收集，再由批次获取名额。

| 配置字段 | 限制范围 | 默认行为 |
| --- | --- | --- |
| `Options.Executor` | Client 每一次加载尝试 | nil，不限制执行 |
| `QueryOptions.Executor` | 本次调用或查询对象发起的加载 | nil，继承 Client 的 Executor |
| `QueryOptions.DisableExecutor` | 跳过外层 Client 加载预算 | false，保留继承或覆盖配置 |
| `MutationOptions.Executor` | Mutation 的业务写入回调 | nil，继承 Client 的 Executor |
| `BatchOptions.Executor` | 收集完成后的实际批量回调 | nil，不限制执行 |

持有名额的回调内部不要再次申请同一执行器。嵌套调用继续传递收到的上下文，便于 soroi 检测 `ErrExecutionReentry`。队列先进先出，排队时间计入超时。回调收到取消信号后，要等它返回才释放名额。

## `Stats`：查看执行与排队情况

`budget.Stats()` 返回整个共享预算的统计，而不是某一个 Client 的统计。

| 字段 | 含义 |
| --- | --- |
| `Active` | 已分配的执行名额，包括取消后尚未返回的回调 |
| `Queued` | 当前等待数量；取消清理完成前可能短暂包含已取消任务 |
| `Rejected` | 因容量已满而返回 `ErrQueueFull` 的累计次数 |

名额移交给等待者后即计入 `Active`。快速开始中，第一个加载未结束时 `Active` 为 1；结束后为 0。

Client 的 `Stats().Loads` 统计逐键逻辑加载，包括排队或被拒绝的加载。`Retries` 和诊断事件的 `Attempts` 统计实际进入的 Client 加载函数；首次调用前就被拒绝时，尝试数为 0。逐键 Fetcher 次数不等于批量后端调用次数，Mutation 也不计入 Client 查询统计。

## 错误与限制

| 条件 | 错误 |
| --- | --- |
| `MaxConcurrent` 非正数或 `MaxQueued` 为负数 | `ErrInvalidExecutionOptions` |
| 执行名额与排队容量均已满 | `ErrQueueFull` |
| 回调 context 已持有所请求的预算 | `ErrExecutionReentry` |
| 排队期间 context 取消或超时 | `context.Canceled` 或 `context.DeadlineExceeded` |

Executor 限制回调的同时执行数量和等待数量，不限制每秒请求数。它不提供持久化任务队列，也不限制缓存字节数、订阅数量、批量收集窗口中的键数或瞬时 goroutine 数。缓存容量和保留时间仍由 Client 配置管理。

[统计缓存决策](observability.zh-CN.md)
