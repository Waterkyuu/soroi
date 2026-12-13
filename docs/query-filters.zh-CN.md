# 查询筛选与批量操作

[English](query-filters.en-US.md)

用户退出租户 42。需要移除该租户的个人资料和通讯录，同时保留租户 99 的个人资料。两家使用相同的资源名称。

## 查询键与租户隔离

两个租户都有个人资料。使用包含租户 ID 和资源名的结构体作为查询键，就能分别管理这些条目。

```go
// ResourceKey identifies a resource within a tenant.
type ResourceKey struct {
	// TenantID separates data belonging to different tenants.
	TenantID int
	// Resource identifies the kind of query result.
	Resource string
}
```

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
defer client.Close()

detailKey := ResourceKey{TenantID: 42, Resource: "profile"}
listKey := ResourceKey{TenantID: 42, Resource: "users"}
otherKey := ResourceKey{TenantID: 99, Resource: "profile"}
if err := soroi.Set(client, detailKey, "Alice"); err != nil {
	panic(err)
}
if err := soroi.Set(client, listKey, []string{"Alice"}); err != nil {
	panic(err)
}
if err := soroi.Set(client, otherKey, "Carol"); err != nil {
	panic(err)
}
```

结构体字段都可比较。租户标识数据归属，资源名标识内容。列表和详情的结果类型可以不同。

## 自定义筛选条件

筛选函数只接受 `ResourceKey` 类型且属于租户 42 的键。

```go
filter := soroi.QueryFilter{
	Predicate: func(key any) bool {
		resource, ok := key.(ResourceKey)
		return ok && resource.TenantID == 42
	},
}
```

`Predicate` 接收 `any`。带 `ok` 的断言会放过无关的字符串键。零值 `QueryFilter{}` 选中**全部已有查询**。若候选集为空，传非 nil 的空 `Keys` 切片。

## 批量失效与移除

对同一组键先标记失效，再移除缓存，对比两次操作后的查询快照。

```go
if err := client.Invalidate(filter, soroi.InvalidateOptions{
	Refetch: soroi.RefetchNone,
}); err != nil {
	panic(err)
}
fmt.Println("detail stale:", soroi.GetState[string](client, detailKey).Stale)
fmt.Println("list stale:", soroi.GetState[[]string](client, listKey).Stale)
fmt.Println("other tenant stale:", soroi.GetState[string](client, otherKey).Stale)
```

`RefetchNone` 不启动新请求，此时旧值还能读到。接下来移除选中的条目。每次操作都会重新求值。

```go
if err := client.Remove(filter); err != nil {
	panic(err)
}
fmt.Println("detail retained:", soroi.GetState[string](client, detailKey).HasData)
fmt.Println("list retained:", soroi.GetState[[]string](client, listKey).HasData)
fmt.Println("other tenant data:", soroi.GetState[string](client, otherKey).Data)
```

```text
detail stale: true
list stale: true
other tenant stale: false
detail retained: false
list retained: false
other tenant data: Carol
```

<details>
<summary>完整示例 · main.go</summary>

```go
package main

import (
	"fmt"
	"time"

	"github.com/Waterkyuu/soroi"
)

// ResourceKey identifies a resource within a tenant.
type ResourceKey struct {
	// TenantID separates data belonging to different tenants.
	TenantID int
	// Resource identifies the kind of query result.
	Resource string
}

// main invalidates and removes tenant 42's cached results without affecting tenant 99.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
	defer client.Close()

	detailKey := ResourceKey{TenantID: 42, Resource: "profile"}
	listKey := ResourceKey{TenantID: 42, Resource: "users"}
	otherKey := ResourceKey{TenantID: 99, Resource: "profile"}
	if err := soroi.Set(client, detailKey, "Alice"); err != nil {
		panic(err)
	}
	if err := soroi.Set(client, listKey, []string{"Alice"}); err != nil {
		panic(err)
	}
	if err := soroi.Set(client, otherKey, "Carol"); err != nil {
		panic(err)
	}

	filter := soroi.QueryFilter{
		Predicate: func(key any) bool {
			resource, ok := key.(ResourceKey)
			return ok && resource.TenantID == 42
		},
	}
	if err := client.Invalidate(filter, soroi.InvalidateOptions{
		Refetch: soroi.RefetchNone,
	}); err != nil {
		panic(err)
	}
	fmt.Println("detail stale:", soroi.GetState[string](client, detailKey).Stale)
	fmt.Println("list stale:", soroi.GetState[[]string](client, listKey).Stale)
	fmt.Println("other tenant stale:", soroi.GetState[string](client, otherKey).Stale)

	if err := client.Remove(filter); err != nil {
		panic(err)
	}
	fmt.Println("detail retained:", soroi.GetState[string](client, detailKey).HasData)
	fmt.Println("list retained:", soroi.GetState[[]string](client, listKey).HasData)
	fmt.Println("other tenant data:", soroi.GetState[string](client, otherKey).Data)
}
```

</details>

## 筛选条件组合

同时指定 `Keys`、`Tags` 和 `Predicate` 时，各条件都要满足。`Tags` 内部只需命中一个标签。例如给上面的筛选器增加 `Keys: []any{detailKey, otherKey}`，就只会选出租户 42 的个人资料。

| 字段 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `Keys` | `[]any` | nil | 限制候选键；nil 不限制，非 nil 的空切片不选择任何键 |
| `Tags` | `[]string` | nil | 要求命中任一已登记标签；nil 不限制，非 nil 的空切片不选择任何键 |
| `Predicate` | `func(key any) bool` | nil | 对候选键进一步筛选；nil 表示接受所有候选键 |

| 筛选配置 | 选中范围 |
| --- | --- |
| `soroi.QueryFilter{}` | 全部已有查询 |
| `soroi.QueryFilter{Keys: nil}` | 全部已有查询 |
| `soroi.QueryFilter{Keys: []any{}}` | 零个查询 |
| `soroi.QueryFilter{Keys: []any{"users"}}` | 已有的 `"users"` 查询 |
| `soroi.QueryFilter{Predicate: func(key any) bool { return key == "users" }}` | 已有的 `"users"` 查询 |

## 批量操作与返回值

| 方法 | 返回值 | 对选中查询的影响 |
| --- | --- | --- |
| `client.Invalidate(target, options...)` | `error` | 保留数据并标记为过期，按配置安排刷新；不等待刷新结束 |
| `client.InvalidateAndWait(ctx, target, options...)` | `([]RefreshResult, error)` | 标记为过期，并等待本次失效所关联的刷新结果 |
| `client.Cancel(target)` | `error` | 取消正在进行的共享加载，保留已完成的数据和订阅 |
| `client.Remove(target)` | `error` | 取消正在进行的共享加载，清除缓存数据、错误和对应清理定时器，保留订阅 |

筛选本身不会创建缺失的查询。条件函数在锁外处理一份候选快照。筛选开始后新建的键可能需要下一次操作才能匹配。切换账号前关闭旧视图，以免再次发起请求。

## 错误处理与上下文取消

`InvalidateAndWait` 的 `ctx` 必须是非 nil 的 `context.Context`。

| 情况 | 返回行为 |
| --- | --- |
| nil 目标、不可比较键、键列表包含非法键 | `ErrInvalidKey`，操作不产生部分变更，也不调用条件函数 |
| 直接传入 nil 的 `func(any) bool` | `ErrInvalidKey` |
| `QueryFilter.Predicate` 为 nil | 合法，不增加条件限制 |
| 调用时 Client 已关闭 | `ErrClosed`，不调用条件函数 |
| 条件函数执行期间关闭 Client | 在应用操作前返回 `ErrClosed` |
| `InvalidateAndWait` 的 context 在调用前已取消 | 返回 context 错误，不筛选、不失效 |
| 等待刷新期间 context 取消 | 结束当前调用尚未完成的等待；Client 管理的刷新继续执行 |

需要停止实际刷新时，显式调用 `Cancel` 或 `Remove`。`InvalidateAndWait` 的逐键刷新错误及执行预算错误见[失效与刷新](invalidation.zh-CN.md)。

[按标签分组](query-tags.zh-CN.md) · [等待刷新](invalidation.zh-CN.md)
