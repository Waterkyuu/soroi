# 无限查询与游标分页

[English](infinite-queries.en-US.md)

任务列表只有一行。用户再点一次「加载更多」，应该添上一行，保留第一行。服务端不再给出游标时，按钮消失。

## 分页响应与游标

在包级别定义响应类型。即使这一页只有一行，也可能还有下一页。判断依据是游标。

```go
// TaskPage is one response from the task service.
type TaskPage struct {
	// Items contains this page's task titles.
	Items []string
	// NextCursor is empty when no more pages remain.
	NextCursor string
}
```

在 `main` 中，第一次请求传入空游标。示例服务只返回一次 `"next"`。对接真实接口时替换这个函数，传递游标和上下文。

```go
client := soroi.NewClient(soroi.Options{})
defer client.Close()
ctx := context.Background()

fetchPage := func(_ context.Context, cursor string) (TaskPage, error) {
	if cursor == "" {
		return TaskPage{Items: []string{"Write docs"}, NextCursor: "next"}, nil
	}
	return TaskPage{Items: []string{"Fix tests"}}, nil
}
```

## 无限查询定义

所有页面使用同一个查询键，各页的请求参数由游标区分。

```go
tasks := soroi.InfiniteQuery(
	client,
	"tasks",
	"",
	fetchPage,
	func(page soroi.PageContext[TaskPage, string]) (string, bool) {
		return page.LastPage.NextCursor, page.LastPage.NextCursor != ""
	},
	soroi.QueryOptions{Disable: true},
)
defer tasks.Close()
```

键标识整张列表，应包含筛选条件。第三个参数是首页游标。回调返回下一个游标和是否还有下一页。设置 `Disable` 后，首次点击才会加载第一页。

## 分页追加与结果累积

下面的两次 `FetchNextPage` 调用分别对应首次加载和追加下一页。

```go
for range 2 {
	data, err := tasks.FetchNextPage(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Println("pages:", len(data.Pages), "more:", tasks.Snapshot().HasNextPage)
}
for _, page := range tasks.Snapshot().Data.Pages {
	fmt.Println(page.Items)
}
```

```text
pages: 1 more: true
pages: 2 more: false
[Write docs]
[Fix tests]
```

`FetchNextPage` 返回累积列表。按顺序展示 `Data.Pages`。在 `InfiniteSnapshot` 中，`Data.PageParams[i]` 是取得第 `i` 页时用的参数，页内的 `NextCursor` 则用于下一页。

<details>
<summary>完整示例 · main.go</summary>

```go
package main

import (
	"context"
	"fmt"

	"github.com/Waterkyuu/soroi"
)

// TaskPage is one response from the task service.
type TaskPage struct {
	// Items contains this page's task titles.
	Items []string
	// NextCursor is empty when no more pages remain.
	NextCursor string
}

// main loads two task pages and reads the accumulated result.
func main() {
	client := soroi.NewClient(soroi.Options{})
	defer client.Close()
	ctx := context.Background()

	fetchPage := func(_ context.Context, cursor string) (TaskPage, error) {
		if cursor == "" {
			return TaskPage{Items: []string{"Write docs"}, NextCursor: "next"}, nil
		}
		return TaskPage{Items: []string{"Fix tests"}}, nil
	}

	tasks := soroi.InfiniteQuery(
		client,
		"tasks",
		"",
		fetchPage,
		func(page soroi.PageContext[TaskPage, string]) (string, bool) {
			return page.LastPage.NextCursor, page.LastPage.NextCursor != ""
		},
		soroi.QueryOptions{Disable: true},
	)
	defer tasks.Close()

	for range 2 {
		data, err := tasks.FetchNextPage(ctx)
		if err != nil {
			panic(err)
		}
		fmt.Println("pages:", len(data.Pages), "more:", tasks.Snapshot().HasNextPage)
	}
	for _, page := range tasks.Snapshot().Data.Pages {
		fmt.Println(page.Items)
	}
}
```

</details>

## 分页状态与游标历史

第一次点击传入 `""`，第二次传入 `"next"`。返回的 `InfiniteData` 里，`PageParams` 保存了这两次输入，分别对应两页内容。追加时根据 `FetchingNextPage` 在末行旁显示加载指示。整张列表刷新时，`Fetching` 为真，`FetchingNextPage` 为假。

继续加载回调可以借助 `LastPageParam` 检查游标是否前进。`AllPages` 和 `AllPageParams` 包含最后一页。整表刷新时，它们只包含本轮已经成功重新加载的部分。

## 已加载页面的刷新

`Refetch` 从初始参数开始刷新已加载序列。第一页内容变化时，后续游标也可能变化。刷新过程中暂停追加。收到 `ErrQueryBusy` 时，等正在进行的操作结束后再接受下一次点击。

## 分页查询配置

加载策略复用现有 [QueryOptions](query-options.zh-CN.md)：

| 配置 | 效果 |
| --- | --- |
| `Disable`、`SetEnabled` | 控制自动加载；默认允许加载 |
| `RefetchInterval` | 刷新已加载的页；非正值禁用轮询 |
| `Retry`、`RetryIf`、`RetryDelay` | 仅重试失败页，不重复本次操作中已经成功的前页 |
| `Timeout`、`Executor` | 覆盖整个操作，包括等待；每个取页回调分别获取执行容量 |

## 错误处理

| 情况 | 处理方式 |
| --- | --- |
| `ErrQueryBusy` | 追加与首次加载、刷新冲突，或刷新与追加冲突；等待当前操作结束后重试。 |
| 页请求失败 | 读取返回错误或 `Snapshot().Err`；继续展示保留的数据，按需重试对应操作。 |
| 上下文取消或超时 | 处理上下文错误；共享请求的取消沿用普通查询的所有权规则。 |
| key 无效、类型不兼容、加载函数为 nil 或配置过多 | 检查 `Snapshot().Err` 或初始更新；沿用已有查询错误，不会发起加载。 |
| `getNextPageParam` 为 nil | 必须提供继续加载回调；为空时在注册订阅前 panic。 |

## 行为与限制

- 同 key 的 Handle 共享页和进行中的请求。并发追加合并，并发刷新也合并；不同类型的操作发生冲突时不排队。同 key 必须使用一致的页类型、参数类型和分页语义。
- 继续加载回调必须快速返回且无副作用，在加载、快照读取和更新投递时于 Client 锁外执行，可能被并发调用。
- 完整序列是一份缓存值，占一个 LRU 条目。新鲜期和最大数据年龄针对整份结果；追加成功会安装新值并更新相应时间。保留多少页由应用控制。
- 现有 `Get`、`Set`、`Update`、`Invalidate`、`InvalidateAndWait`、`Cancel` 和 `Remove` 操作列表 key。手动修改时复制相关数据，保持 `Pages` 和 `PageParams` 等长且顺序对应。
- 分页向前追加，是否结束由继续加载标记决定，与单页数据长度无关。

[观察状态变化](queries.zh-CN.md) · [重试失败的分页请求](query-options.zh-CN.md)
