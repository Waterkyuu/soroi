# 写入操作与缓存同步

[English](mutations.en-US.md)

用户把 Alice 改成 Bob。保存接口会返回最新资料，但用户列表由服务端排序，只有服务端知道 Bob 应该排在哪里。

## 列表查询与订阅

用户打开列表时，页面通过 `Query` 订阅用户数据。保存新名字后，这份订阅将接收刷新结果。

```go
// User contains the profile returned by the backend.
type User struct {
	// Name contains the user's display name.
	Name string
}
```

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
ctx := context.Background()

var backend atomic.Value
backend.Store(User{Name: "Alice"})
getUsers := func(context.Context) ([]User, error) {
	return []User{backend.Load().(User)}, nil
}
users := soroi.Query(client, "users", getUsers)
defer users.Close()
before, err := soroi.Fetch(ctx, client, "users", getUsers)
if err != nil {
	panic(err)
}
fmt.Println("before:", before[0].Name)
```

`backend` 模拟数据库。`users` 保持列表订阅。`Fetch` 等待首个结果，保证开始改名前页面已经显示 Alice。

## 写入函数与成功回调

将保存操作交给 `Mutation` 的写入函数。写入成功后，`onSuccess` 更新详情并请求最新列表。

```go
rename := soroi.Mutation(client, func(ctx context.Context, name string) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, err
	}
	user := User{Name: name}
	backend.Store(user)
	return user, nil
}, func(ctx context.Context, user User, _ string) error {
	updateErr := soroi.Set(client, "user:42", user)
	_, refreshErr := client.InvalidateAndWait(ctx, "users")
	return errors.Join(updateErr, refreshErr)
})
defer rename.Close()
```

第一个函数提交一次业务写入。第二个函数是 `onSuccess`，可以拿到返回的 `User` 和原始输入。它用 `Set` 写回已知详情，再等待有订阅的列表重新加载。创建 `Mutation` 时两个函数都不会执行。

## 写入错误与同步错误

调用 `Mutate` 后，分别检查写入和缓存同步的结果，再决定需要重试的操作。

```go
result, err := rename.Mutate(ctx, "Bob")
if err != nil {
	panic(err)
}
if result.SyncErr != nil {
	panic(result.SyncErr)
}
```

第一个错误属于业务写入。`result.SyncErr` 表示写入成功，但后续缓存同步有失败。示例遇错即停止。真实界面中，若只有 `SyncErr`，应提示保存成功，再单独重试失败的刷新。在付款或创建记录的场景里，重做业务写入可能造成重复操作。

```go
after := users.Snapshot().Data
detailValue, ok := soroi.Get[User](client, "user:42")
if !ok {
	panic("missing user detail")
}
fmt.Println("detail:", detailValue.Name)
fmt.Println("list:", after[0].Name)
```

```text
before: Alice
detail: Bob
list: Bob
```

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

// User contains the profile returned by the backend.
type User struct {
	// Name contains the user's display name.
	Name string
}

// main synchronizes a detail cache and an observed list after changing a user.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	ctx := context.Background()

	var backend atomic.Value
	backend.Store(User{Name: "Alice"})
	getUsers := func(context.Context) ([]User, error) {
		return []User{backend.Load().(User)}, nil
	}
	users := soroi.Query(client, "users", getUsers)
	defer users.Close()
	before, err := soroi.Fetch(ctx, client, "users", getUsers)
	if err != nil {
		panic(err)
	}
	fmt.Println("before:", before[0].Name)

	rename := soroi.Mutation(client, func(ctx context.Context, name string) (User, error) {
		if err := ctx.Err(); err != nil {
			return User{}, err
		}
		user := User{Name: name}
		backend.Store(user)
		return user, nil
	}, func(ctx context.Context, user User, _ string) error {
		updateErr := soroi.Set(client, "user:42", user)
		_, refreshErr := client.InvalidateAndWait(ctx, "users")
		return errors.Join(updateErr, refreshErr)
	})
	defer rename.Close()
	result, err := rename.Mutate(ctx, "Bob")
	if err != nil {
		panic(err)
	}
	if result.SyncErr != nil {
		panic(result.SyncErr)
	}

	after := users.Snapshot().Data
	detailValue, ok := soroi.Get[User](client, "user:42")
	if !ok {
		panic("missing user detail")
	}
	fmt.Println("detail:", detailValue.Name)
	fmt.Println("list:", after[0].Name)
}
```

</details>

## 写入状态与并发限制

写入和同步期间，界面可以根据 `Pending` 状态禁用保存按钮。

初次绘制用 `rename.Snapshot()`，之后从 `rename.Updates()` 接收状态。等待同步时仍为 Pending。同一个句柄上的重叠调用返回 `ErrMutationBusy`。多个句柄之间仍需由应用保护写入。

这里的 `rename` 是一个 `MutationHandle[string, User]`。调用方通过 `MutationResult[User]` 获得本次保存的结果，其他视图可以订阅同一句柄的最新 `MutationSnapshot[User]`。如果保存后无需同步缓存，`Mutation` 的第三个参数传 `nil` 即可。

## 写入配置

| `MutationOptions` 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `Executor` | nil，继承 Client 配置 | 限制写入回调的并发和排队数量 |

原 `MutationOptions[I, V].OnSuccess` 字段改为 `Mutation` 的第三个参数。迁移时移除 `MutationOptions` 的类型参数，并单独传入成功回调。回调的结果或输入类型与写入函数不匹配时，编译器会拒绝该调用。

执行配置可以省略，最多传入一份。多份配置会创建失败句柄，通过 `Snapshot().Err`、`Updates()` 的初始状态和后续 `Mutate` 调用报告 `ErrTooManyOptions`，不会执行写入或成功回调。配置会被复制；回调捕获的应用数据仍需自行保护。缓存键和失效条件应包含影响结果的租户及用户范围。

[执行预算](execution.zh-CN.md)只在业务写入回调期间占用名额，在缓存同步前释放。Client 的查询重试和超时配置不作用于 Mutation；写入截止时间通过 `Mutate` 的 context 设置。

## 取消与关闭

调用者取消、`rename.Close()` 或 Client 关闭都会取消写入 context。业务函数需要响应取消；`Close()` 不等待忽略取消的函数返回。

显式关闭句柄会立即关闭 `Updates()`，重复关闭没有影响。Client 关闭也会异步关闭所属 Mutation 的更新通道。业务函数未结束前，`Mutate` 仍可能继续等待。

取消不能证明远端写入已经回滚。如果业务函数在取消后仍返回成功，soroi 会继续执行缓存同步，并保留成功结果。已关闭句柄不再发送通知，但 `Snapshot()` 仍会记录最终结果；Client 已关闭时，缓存同步可能返回单独的 `SyncErr`。

## 错误处理

| 条件 | 错误或结果 |
| --- | --- |
| 写入函数为 nil | `ErrNoMutator` |
| 同一句柄正在执行 | `ErrMutationBusy` |
| 句柄已关闭 | `ErrMutationClosed` |
| Client 已关闭 | `ErrClosed` |
| 执行并发和排队容量均已满 | `ErrQueueFull`，不执行业务函数 |
| 开始前 context 已取消 | context 错误，不执行业务函数 |
| 业务函数返回错误 | 通过返回的 `error` 和快照的 `Err` 报告 |
| 写入成功后缓存同步失败 | 通过结果和快照的 `SyncErr` 报告 |

构造错误通过 `Snapshot().Err`、`Updates()` 的初始状态和后续 `Mutate` 返回。该功能不提供跨键事务、后端回滚或自动幂等处理。

[用标签刷新多个视图](query-tags.zh-CN.md) · [检查每个键的结果](invalidation.zh-CN.md)
