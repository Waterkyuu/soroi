# Infinite queries and cursor pagination

[简体中文](infinite-queries.zh-CN.md)

The task list has one row. A second click should add another row, keep the first, and hide the button when the service has no cursor left.

## Page responses and cursors

Place this type at package scope. A short page can still have a successor. Only the cursor decides.

```go
// TaskPage is one response from the task service.
type TaskPage struct {
	// Items contains this page's task titles.
	Items []string
	// NextCursor is empty when no more pages remain.
	NextCursor string
}
```

Inside `main`, the first request sends an empty cursor. The sample service returns `"next"` once. Replace this function with the API call that accepts your cursor.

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

## Infinite query definition

All pages share one query key. Each cursor identifies the request for a particular page.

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

The key identifies the list, including any filters. The third argument is the initial page parameter. The callback returns the next parameter and whether it exists. `Disable` lets the first click request page one instead of scheduling it on mount.

## Page appends and accumulated results

The two calls to `FetchNextPage` load the first page and append the next one.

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

`FetchNextPage` returns the accumulated list. Render `Data.Pages` in order. In an `InfiniteSnapshot`, `PageParams[i]` in the accumulated data is the input used to fetch page `i`, while `NextCursor` in that page is the input for its successor.

<details>
<summary>Complete example · main.go</summary>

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

## Pagination state and cursor history

The first click sends `""`. The second sends `"next"`. Inspect the returned `InfiniteData` to see that `PageParams` retains both inputs alongside the two pages. While a request is active, use `FetchingNextPage` to show a spinner next to the last row. A refresh of the entire list has `Fetching` set but leaves `FetchingNextPage` false.

A continuation callback can use `LastPageParam` to check whether the cursor advanced. `AllPages` and `AllPageParams` include the last page. During a refresh they contain only the successfully reloaded prefix.

## Refresh behavior for loaded pages

`Refetch` reloads the sequence from the initial parameter. A changed first response can change which cursor follows. Avoid starting an append during refresh. When `ErrQueryBusy` is returned, wait for the current operation to settle before accepting another click.

## Pagination options

Reuse [QueryOptions](query-options.en-US.md) for loading policy:

| Configuration | Effect |
| --- | --- |
| `Disable`, `SetEnabled` | Control automatic loading; the default permits loading |
| `RefetchInterval` | Refresh loaded pages; non-positive values disable polling |
| `Retry`, `RetryIf`, `RetryDelay` | Retry the failed page without repeating earlier successful pages within the operation |
| `Timeout`, `Executor` | Bound the entire operation, including waits; acquire execution capacity for each page callback |

## Error handling

| Condition | Handling |
| --- | --- |
| `ErrQueryBusy` | Appending conflicts with initial loading or refreshing, or refreshing conflicts with appending. Wait for the active operation and try again. |
| Page request fails | Report the returned error or `Snapshot().Err`; continue displaying retained data and retry the operation as needed. |
| Context canceled or timed out | Handle the context error; shared-request cancellation follows the ordinary query ownership rules. |
| Invalid key, incompatible type, nil fetcher, or extra options | Inspect `Snapshot().Err` or the initial update; existing query errors apply and no load starts. |
| Nil `getNextPageParam` | Supply a continuation callback; construction panics before subscribing when it is nil. |

## Behavior and limitations

- Same-key handles share pages and in-flight requests. Concurrent appends merge, as do concurrent refreshes; conflicting operation kinds are not queued. Use consistent page types, parameter types, and pagination semantics for the same key.
- The continuation callback must return promptly and be pure. It runs outside the Client lock during loading, snapshot reads, and update delivery, and can run concurrently.
- The complete sequence is one cache value and one LRU entry. Freshness and maximum age apply to the aggregate; a successful append installs a new value and renews those times. The application controls the number of retained pages.
- Existing `Get`, `Set`, `Update`, `Invalidate`, `InvalidateAndWait`, `Cancel`, and `Remove` operate on the list key. For manual updates, copy modified data and keep `Pages` and `PageParams` equal in length and corresponding order.
- Pagination proceeds forward and ends according to the continuation boolean, independently of page length.

[Observe the latest state](queries.en-US.md) · [Retry failed page requests](query-options.en-US.md)
