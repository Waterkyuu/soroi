# 查询失效与刷新

[English](invalidation.en-US.md)

一条消息可以缓存一小时，但用户刚读完就改了内容。确认页需要等新文字显示出来才能关闭。

## 缓存新鲜期与活跃订阅

将消息的新鲜期设为一小时，确保后续刷新由失效操作触发。

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
defer client.Close()
var backend atomic.Value
backend.Store("initial")
load := func(context.Context) (string, error) {
	return backend.Load().(string), nil
}
query := soroi.Query(client, "message", load)
defer query.Close()
ctx := context.Background()
```

订阅使这个键具备自动刷新的条件。先等首轮加载完成，再模拟修改。

```go
before, err := soroi.Fetch(
	ctx,
	client,
	"message",
	load,
)
if err != nil {
	panic(err)
}
fmt.Println("before:", before)
```

## InvalidateAndWait 的执行流程

保存新消息后，确认页调用 `InvalidateAndWait`，等活跃订阅完成刷新再读取快照。

```go
backend.Store("updated")
if _, err := client.InvalidateAndWait(ctx, "message"); err != nil {
	panic(err)
}
after := query.Snapshot().Data
fmt.Println("after:", after)
```

```text
before: initial
after: updated
```

`InvalidateAndWait` 等选中的刷新结束后返回。普通的 `Invalidate` 会在后台启动符合条件的刷新，期间仍可能读到旧消息。若旧内容必须立即消失，使用 `Remove`。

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

// main refreshes an observed value after a successful backend mutation.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
	defer client.Close()
	var backend atomic.Value
	backend.Store("initial")
	load := func(context.Context) (string, error) {
		return backend.Load().(string), nil
	}
	query := soroi.Query(client, "message", load)
	defer query.Close()
	ctx := context.Background()
	before, err := soroi.Fetch(
		ctx,
		client,
		"message",
		load,
	)
	if err != nil {
		panic(err)
	}
	fmt.Println("before:", before)

	backend.Store("updated")
	if _, err := client.InvalidateAndWait(ctx, "message"); err != nil {
		panic(err)
	}
	after := query.Snapshot().Data
	fmt.Println("after:", after)
}
```

</details>

## 逐键刷新结果

用下面的代码替换上面的等待部分，可以区分跳过、成功和失败。多个键可传入 `[]any{"message", "summary"}`。

```go
results, err := client.InvalidateAndWait(ctx, "message")
for _, r := range results {
	fmt.Println(r.Key, r.Refreshed, r.Err)
}
if err != nil {
	panic(err)
}
```

`Refreshed == false` 且错误为空，表示没有符合条件的订阅者，或 `RefetchNone` 跳过了刷新。之前只有 `Fetch` 时，需要下一次显式读取才会重新加载。取消等待会释放当前调用方，其他订阅者仍能继续加载。

## 加载期间的失效与后续刷新

9:00 开始读取消息，9:01 用户保存新内容并调用 `Invalidate`，9:02 旧请求才返回。默认情况下，失效不会取消旧请求，也不会在它结束后自动再加载一次。9:01 到 9:02 之间加入该请求的 `Fetch` 或 `Refetch` 可能返回旧内容，快照中的 `Stale` 为真。

若已启用订阅，保存后可以按页面需求选择刷新方式。

| 页面需要什么 | 调用方式 |
| --- | --- |
| 继续展示现有内容，允许下次读取时刷新 | `Invalidate` 配合 `RefetchNone` |
| 旧请求结束后在后台再加载一次 | `Invalidate` 配合 `RefetchAfterLoad: true` |
| 等待保存后发起的刷新完成 | `InvalidateAndWait`，检查错误和每个键的 `Refreshed` |

若保存操作可以先返回，应用可用下面的调用安排后台刷新。将完整示例中 `backend.Store("updated")` 之后的代码替换为以下片段。循环模拟仍然打开的页面，在收到新消息前保持订阅和客户端存活。

```go
if err := client.Invalidate("message", soroi.InvalidateOptions{
	RefetchAfterLoad: true,
}); err != nil {
	panic(err)
}
for state := range query.Updates() {
	if state.Err != nil {
		panic(state.Err)
	}
	if state.HasData && !state.Stale && !state.Fetching {
		fmt.Println("after:", state.Data)
		break
	}
}
```

示例仍输出 `after: updated`。没有旧请求时，默认的 `RefetchObserved` 会直接刷新有启用订阅的键。旧请求运行期间，多次请求补刷只安排一次后续加载。等待中的刷新再次被标记失效，可能返回 `ErrRefreshInvalidated`。若本地 `Set` 抢先写入，可能返回 `ErrRefreshSuperseded`。决定是否重试前先检查当前值。

## 错误处理

| 错误 | 条件 |
| --- | --- |
| `ErrInvalidKey` | nil 目标、nil 条件函数，或批次中存在 nil 或不可比较的键 |
| `ErrClosed` | 客户端已关闭，即使目标不会匹配任何键 |
| `ErrRefreshInvalidated` | 等待的刷新在运行期间再次失效 |
| `ErrRefreshSuperseded` | 本地 `Set` 或 `Update` 替换了等待的刷新 |
| `ErrExecutionReentry` | 等待者已经持有选中刷新的执行预算 |

后三种错误属于 `InvalidateAndWait`；加载和 context 错误也通过其逐键结果返回。`Invalidate` 保持不等待，仅返回目标选择错误。

在未关闭的客户端上，nil 或空 `[]any` 批次成功返回。其他切片类型不作为批次处理，返回 `ErrInvalidKey`。批次中有非法键时，在标记任何键失效前拒绝操作。后台刷新错误通过查询状态报告，不由 `Invalidate` 返回。

[按标签选择目标](query-tags.zh-CN.md) · [把刷新限制在当前租户](query-filters.zh-CN.md)
