# 查询标签与关联失效

[English](query-tags.en-US.md)

Alice 属于租户 42。改名后要刷新个人资料和公司通讯录。租户 99 恰好也有同一编号的用户，名字仍应是 Carol。

## 查询键与标签作用域

查询键区分具体资源，标签关联同一租户下需要一起刷新的查询。

```go
// User is the user data returned by detail and list queries.
type User struct {
	// Name contains the user's display name.
	Name string
}
```

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
defer client.Close()
ctx := context.Background()
var backend atomic.Value
backend.Store(User{Name: "Alice"})
tags := []string{"tenant:42:users"}
```

示例数据源保存一份不可变的资料。租户标识必须进入键本身。标签用于之后的分组操作，两个租户误用了同一个键时，标签无法隔离结果。

## 跨类型查询的标签绑定

详情与列表使用独立的键，两个查询定义都绑定 `tenant:42:users`。

```go
detailDefinition, err := soroi.QueryDefinition("tenant:42:user:7", func(context.Context) (User, error) {
	return backend.Load().(User), nil
})
if err != nil {
	panic(err)
}
detailDefinition.Tags = tags
listDefinition, err := soroi.QueryDefinition("tenant:42:users", func(context.Context) ([]User, error) {
	return []User{backend.Load().(User)}, nil
})
if err != nil {
	panic(err)
}
listDefinition.Tags = tags
```

详情返回 `User`，列表返回 `[]User`。两份 `Definition.Tags` 包含同一标签。定义与客户端一起使用时才登记标签，仅创建定义不会登记键。

## 租户隔离与标签登记

租户 99 的用户编号同样是 7。为这份查询分配独立标签，用于验证刷新范围。

```go
otherDefinition, err := soroi.QueryDefinition("tenant:99:user:7", func(context.Context) (User, error) {
	return User{Name: "Carol"}, nil
})
if err != nil {
	panic(err)
}
otherDefinition.Tags = []string{"tenant:99:users"}
```

```go
if err := detailDefinition.Prefetch(ctx, client); err != nil {
	panic(err)
}
if err := listDefinition.Prefetch(ctx, client); err != nil {
	panic(err)
}
if err := otherDefinition.Prefetch(ctx, client); err != nil {
	panic(err)
}
detail := detailDefinition.Query(client)
list := listDefinition.Query(client)
defer detail.Close()
defer list.Close()
```

三份数据都已预热，当前只打开租户 42 的两个视图。预取也会登记标签，所以没有打开视图的缓存仍然能被选中。

## 按标签刷新与移除

保存 Bob 后，按租户 42 的标签刷新，再检查两份订阅和租户 99 的缓存值。

```go
backend.Store(User{Name: "Bob"})
filter := soroi.QueryFilter{Tags: []string{"tenant:42:users"}}
results, err := client.InvalidateAndWait(ctx, filter)
if err != nil {
	panic(err)
}
fmt.Println("refreshed:", len(results))
fmt.Println("detail:", detail.Snapshot().Data.Name)
fmt.Println("list:", list.Snapshot().Data[0].Name)
otherUser, ok := soroi.Get[User](client, otherDefinition.Key)
if !ok {
	panic("missing other tenant")
}
fmt.Println("other tenant:", otherUser.Name)
```

`QueryFilter.Tags` 选中两个键。`InvalidateAndWait` 等待已启用的订阅刷新。退出登录时复用同一个筛选条件即可移除这两份缓存。

```go
if err := client.Remove(filter); err != nil {
	panic(err)
}
fmt.Println("selected removed:", !detail.Snapshot().HasData && !list.Snapshot().HasData)
```

```text
refreshed: 2
detail: Bob
list: Bob
other tenant: Carol
selected removed: true
```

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

// User is the user data returned by detail and list queries.
type User struct {
	// Name contains the user's display name.
	Name string
}

// main refreshes tagged detail and list queries without touching another tenant's data.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
	defer client.Close()
	ctx := context.Background()
	var backend atomic.Value
	backend.Store(User{Name: "Alice"})
	tags := []string{"tenant:42:users"}

	detailDefinition, err := soroi.QueryDefinition("tenant:42:user:7", func(context.Context) (User, error) {
		return backend.Load().(User), nil
	})
	if err != nil {
		panic(err)
	}
	detailDefinition.Tags = tags
	listDefinition, err := soroi.QueryDefinition("tenant:42:users", func(context.Context) ([]User, error) {
		return []User{backend.Load().(User)}, nil
	})
	if err != nil {
		panic(err)
	}
	listDefinition.Tags = tags
	otherDefinition, err := soroi.QueryDefinition("tenant:99:user:7", func(context.Context) (User, error) {
		return User{Name: "Carol"}, nil
	})
	if err != nil {
		panic(err)
	}
	otherDefinition.Tags = []string{"tenant:99:users"}
	if err := detailDefinition.Prefetch(ctx, client); err != nil {
		panic(err)
	}
	if err := listDefinition.Prefetch(ctx, client); err != nil {
		panic(err)
	}
	if err := otherDefinition.Prefetch(ctx, client); err != nil {
		panic(err)
	}
	detail := detailDefinition.Query(client)
	list := listDefinition.Query(client)
	defer detail.Close()
	defer list.Close()

	backend.Store(User{Name: "Bob"})
	filter := soroi.QueryFilter{Tags: []string{"tenant:42:users"}}
	results, err := client.InvalidateAndWait(ctx, filter)
	if err != nil {
		panic(err)
	}
	fmt.Println("refreshed:", len(results))
	fmt.Println("detail:", detail.Snapshot().Data.Name)
	fmt.Println("list:", list.Snapshot().Data[0].Name)
	otherUser, ok := soroi.Get[User](client, otherDefinition.Key)
	if !ok {
		panic("missing other tenant")
	}
	fmt.Println("other tenant:", otherUser.Name)

	if err := client.Remove(filter); err != nil {
		panic(err)
	}
	fmt.Println("selected removed:", !detail.Snapshot().HasData && !list.Snapshot().HasData)
}
```

</details>

## 标签保留规则

同键的新视图可以补充标签。仅关闭该视图不会撤销登记，`Set` 和 `Update` 也会保留已有标签。要停止请求用 `Cancel`，要移除数据用 `Remove`。

## 标签匹配规则

- 多个标签采用“任一匹配”：`Tags: []string{"users", "orders"}` 选择包含 `"users"` 或 `"orders"` 的查询。
- `Keys`、`Tags` 和 `Predicate` 之间取交集。键须同时满足每个已设置的限制。
- 标签按字符串精确匹配，区分大小写，不进行前缀匹配或空白处理。空字符串也是一个普通标签值。
- 同一查询声明多个匹配标签或筛选列表重复标签时，该查询仍只处理一次。
- 显式 `Keys` 的首次出现顺序决定结果顺序；未指定键列表时顺序没有保证。

以下局部片段可放在业务函数内，选择两个指定键中带有任一指定标签的查询，再排除详情键：

```go
filter := soroi.QueryFilter{
    Keys: []any{"tenant:42:user:7", "tenant:42:users"},
    Tags: []string{"tenant:42:users", "tenant:42:orders"},
    Predicate: func(key any) bool {
        return key != "tenant:42:user:7"
    },
}
```

只有已登记且仍由 Client 持有的查询参与筛选。未使用的定义、缺失键和未登记目标标签的查询不会被选中。条件函数只接收已满足键和标签条件的候选键，其他[统一筛选规则](query-filters.zh-CN.md)保持一致。

## 同键标签合并与生命周期

同一查询键被多个定义或消费者使用时，登记的标签取并集，不按调用顺序覆盖。关闭某个查询对象不会撤销它已经登记的标签。即使通过不声明标签的入口读取同一个键，已有标签也继续保留。

| 状态变化 | 标签行为 |
| --- | --- |
| 加载完成或失败、失效、取消、`Set`、`Update` | 保留已有标签 |
| 删除或淘汰数据后仍保留订阅或查询状态 | 标签随保留的查询状态继续存在 |
| 无订阅的键被 `Remove`、`Clear`、容量淘汰或 GC 完整移除 | 一并释放标签 |
| Client 关闭 | 释放该 Client 的全部标签 |

`MaxAge` 到期使数据不可用，不代表查询状态已经完整移除；标签是否保留取决于现有查询状态的清理规则。

重新声明标签会增加关联，不会删除旧标签。需要替换某个键的标签集合时，先关闭该键的全部订阅，再调用 `Remove(key)` 完整释放旧状态，随后使用新的定义。生命周期策略见[缓存与生命周期](cache.zh-CN.md)。

## 标签校验与并发安全

非法键、结果类型冲突、未满足加载要求的 nil Fetcher，以及调用前已经取消的 context，不登记标签。查询已登记后发生后端失败或等待取消，不回滚登记。

筛选在 Client 锁内读取已登记标签，业务条件函数在锁外执行。标签匹配基于本次筛选开始时的查询状态；条件函数执行期间新增的标签不会扩大本次选中范围。筛选与后端写入不构成事务。

调用者需要同步对定义切片及条件函数捕获数据的并发修改。查询键仍需包含影响结果的参数和身份范围；多租户共享一个 Client 时，使用包含租户范围的标签，例如 `"tenant:42:users"`，或结合键条件限制目标。

[组合键、标签和条件](query-filters.zh-CN.md) · [通知其他进程](shared-invalidation.zh-CN.md)
