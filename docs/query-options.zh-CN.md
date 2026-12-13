# 查询定义与配置

[English](query-options.en-US.md)

用户尚未登录时，欢迎区域已经出现在页面上。这时请求数应为零。等身份确定，再预取欢迎语，让页面直接复用结果。

## 查询定义

欢迎语的查询定义包含键、加载函数和加载策略。此时尚未创建订阅。

```go
client := soroi.NewClient(soroi.Options{})
defer client.Close()
ctx := context.Background()
hour := time.Hour
calls := 0
definition, err := soroi.QueryDefinition("greeting", func(context.Context) (string, error) {
	calls++
	return "hello", nil
}, soroi.QueryOptions{Disable: true, StaleTime: &hour})
if err != nil {
	panic(err)
}
```

`QueryDefinition` 从函数推断结果为 `string`，将键、函数和至多一个 `QueryOptions` 封装在一起。传入多份配置返回 `ErrTooManyOptions`。客户端在实际使用时检查键和类型。如果欢迎语因人而异，键中要包含用户 ID。

## 条件加载与预取

页面先订阅欢迎语。登录完成后，应用显式调用 `Prefetch` 加载数据，再通过 `Fetch` 读取。

```go
query := definition.Query(client)
defer query.Close()
fmt.Println("initial calls:", calls)
if err := definition.Prefetch(ctx, client); err != nil {
	panic(err)
}
value, err := definition.Fetch(ctx, client)
if err != nil {
	panic(err)
}
fmt.Println(value, "calls:", calls)
```

`Disable` 阻止这份订阅自动请求。主动调用 `Prefetch` 仍会加载数据并通知订阅者，它只返回错误。`Fetch` 直接复用新鲜结果。`&hour` 只覆盖这份定义的新鲜期，其他键不受影响。

## 缓存失效后的重新加载

欢迎语发生变化时，即使结果仍在一小时的新鲜期内，也可以主动将其标记为失效。

```go
if err := client.Invalidate(definition.Key); err != nil {
	panic(err)
}
if _, err := definition.Fetch(ctx, client); err != nil {
	panic(err)
}
fmt.Println("refreshed calls:", calls)
```

```text
initial calls: 0
hello calls: 1
refreshed calls: 2
```

被禁用的句柄仍在订阅。失效操作将数据标记为陈旧，下一次主动读取触发第二次加载。

<details>
<summary>完整示例 · main.go</summary>

```go
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main reuses a typed definition without creating a second cache or automatic loading.
func main() {
	client := soroi.NewClient(soroi.Options{})
	defer client.Close()
	ctx := context.Background()
	hour := time.Hour
	calls := 0
	definition, err := soroi.QueryDefinition("greeting", func(context.Context) (string, error) {
		calls++
		return "hello", nil
	}, soroi.QueryOptions{Disable: true, StaleTime: &hour})
	if err != nil {
		panic(err)
	}
	query := definition.Query(client)
	defer query.Close()
	fmt.Println("initial calls:", calls)
	if err := definition.Prefetch(ctx, client); err != nil {
		panic(err)
	}
	value, err := definition.Fetch(ctx, client)
	if err != nil {
		panic(err)
	}
	fmt.Println(value, "calls:", calls)
	if err := client.Invalidate(definition.Key); err != nil {
		panic(err)
	}
	if _, err := definition.Fetch(ctx, client); err != nil {
		panic(err)
	}
	fmt.Println("refreshed calls:", calls)
}
```

</details>

把 `hour := time.Hour` 改成 `hour := time.Duration(0)`，让这份定义采用与客户端默认值相同的零新鲜期。`Prefetch` 完成后数据立即变旧，紧接着的 `Fetch` 仍会加载。此时第二行输出变成 `hello calls: 2`，失效后则是 `refreshed calls: 3`。

## 订阅轮询

下面是独立的 `main.go`。任务服务每次返回更高的进度。即使结果在一分钟内仍然新鲜，`RefetchInterval` 也会每三秒触发一次后台刷新。

```go
package main

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main follows one job until the simulated service reports completion.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()

	var calls atomic.Int32
	load := func(context.Context) (int32, error) {
		return min(100, calls.Add(1)*40), nil
	}
	job := soroi.Query(client, "job:42", load, soroi.QueryOptions{
		RefetchInterval: 3 * time.Second,
	})
	defer job.Close()

	for state := range job.Updates() {
		if state.Err != nil {
			panic(state.Err)
		}
		if !state.HasData || state.Fetching {
			continue
		}
		fmt.Printf("progress: %d%%\n", state.Data)
		if state.Data == 100 {
			return
		}
	}
}
```

```text
progress: 40%
progress: 80%
progress: 100%
```

首次加载立即启动，后两行通常分别在第 3 秒和第 6 秒出现。刷新期间快照仍有上一次的进度，循环跳过 `Fetching` 状态，避免重复打印。进度达到 100% 后退出循环并关闭句柄。慢速消费者可能跳过中间状态。

只有启用的订阅才会轮询。`Fetch` 和 `Prefetch` 忽略 `RefetchInterval`。单独设置 `StaleTime` 不会安排请求。

| 发生的变化 | 下次刷新 |
| --- | --- |
| 第二份订阅设置 10 秒 | 仍共用 3 秒的调度。同为最短间隔时，用最早创建的那份订阅的加载函数。 |
| 到点时还在排队、加载或重试 | 跳过本轮，不积压请求。 |
| 禁用 3 秒的句柄 | 余下的 10 秒订阅从头计时。最后一个启用轮询的句柄关闭后停止调度。 |

用 `SetEnabled(false)` 暂停。`Cancel`、`Remove` 和 `Clear` 都不会释放订阅。要更换间隔，创建新句柄并关闭旧句柄。

## 重试策略与超时

在欢迎语的完整示例中，将从 `calls := 0` 到 `QueryDefinition` 调用结束的部分替换为下面的代码，保留后面的错误检查。加载函数第一次返回临时错误，第二次成功。

```go
calls := 0
retries := 1
timeout := 2 * time.Second
definition, err := soroi.QueryDefinition("greeting", func(context.Context) (string, error) {
	calls++
	if calls == 1 {
		return "", fmt.Errorf("greeting unavailable on attempt %d", calls)
	}
	return "hello", nil
}, soroi.QueryOptions{
	Disable:    true,
	StaleTime:  &hour,
	Retry:      &retries,
	Timeout:    &timeout,
	RetryDelay: func(int) time.Duration { return 100 * time.Millisecond },
})
```

```text
initial calls: 0
hello calls: 2
refreshed calls: 3
```

`Retry: &retries` 允许首次失败后再试一次。`Prefetch` 共调用两次加载函数，紧接着的 `Fetch` 命中新鲜缓存。显式失效后再次读取，才触发第三次调用。

两次尝试共用两秒的超时预算。100 毫秒的等待也计入预算，等待期间释放执行名额。加入同一加载的调用方无法延长发起者的超时。上下文取消、超时和 `ErrQueueFull` 均不重试。

## 配置继承与覆盖

指针为 nil 时沿用客户端设置。指向零值则明确选择零，例如仅为某次请求关闭重试。将定义交给其他调用方前设置好 `Definition.Tags` 与 `Definition.Shared`。

| 字段 | 类型 | 默认行为 | 设置后的行为 |
| --- | --- | --- | --- |
| `Disable` | `bool` | false | 等待显式读取或启用订阅后再加载 |
| `RefetchInterval` | `time.Duration` | 不轮询 | 正数间隔为已启用的订阅安排刷新 |
| `StaleTime` | `*time.Duration` | 继承 Client 新鲜期 | 从数据的 `UpdatedAt` 计算新鲜期；零值表示立即过期 |
| `Retry` | `*int` | 继承 Client 重试次数 | 首次失败后的追加尝试次数；零值或负数不重试 |
| `RetryIf` | `func(error) bool` | 继承 Client 错误筛选函数 | 返回 true 才允许追加尝试，仍受次数和终止错误约束 |
| `RetryDelay` | `func(int) time.Duration` | 继承 Client 重试等待策略 | 返回追加尝试前的等待时间；参数从 1 开始 |
| `Timeout` | `*time.Duration` | 继承 Client 加载超时 | 限制整次加载，包括排队、执行和重试等待；零值或负数不额外设置超时 |
| `Executor` | `*Executor` | nil，继承 Client 预算 | 新的加载尝试使用这个共享预算 |
| `DisableExecutor` | `bool` | false | 跳过外层 Client 预算，优先于 `Executor` |

## 配置校验与错误处理

传入多份配置会报告 `ErrTooManyOptions`，支持 `errors.Is` 判断。被拒绝的操作不会加载数据、注册订阅或标签、使本地状态失效，也不会访问共享存储。

| 入口 | 错误报告方式 |
| --- | --- |
| `Fetch`、`Prefetch` 和失效方法 | 返回错误 |
| `Query` | 失败句柄的 `Snapshot().Err`、`Updates()` 初始状态和 `Refetch` |
| `Mutation` | 失败句柄的 `Snapshot().Err`、`Updates()` 初始状态和 `Mutate` |
| `QueryDefinition` | 在构造时立即返回零值 `Definition[V]` 和 `ErrTooManyOptions` |

无效的查询和 Mutation 句柄发布一次错误状态后关闭更新通道。`QueryDefinition` 在创建时直接报告配置错误。设置字段或调用方法前必须检查返回的错误；定义不保留构造错误。

## 共享请求的配置优先级

新加载使用发起者的加载函数、重试配置、超时和执行预算。后加入的同键调用不会覆盖这些设置；加入者的 context 可以结束自己的等待，但其 `Timeout` 配置只用于自己发起的新加载。

失效触发自动刷新时，使用最早创建且仍启用的查询对象配置。该对象关闭或禁用后，由下一个启用对象负责后续自动刷新。手动 `Refetch` 发起新加载时使用当前查询对象配置。

[限制并发尝试](execution.zh-CN.md) · [选择缓存生命周期](cache.zh-CN.md)
