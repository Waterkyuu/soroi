# 缓存读写与生命周期

[English](cache.en-US.md)

本地缓存可以直接读写已有数据。以最多保留两条记录的商品搜索为例，访问顺序决定容量不足时淘汰哪一条，数据年龄决定保留下来的值还能使用多久。

## 本地缓存读写

使用 `Set` 写入已知值。`Get` 返回值和可用标志，`ok` 为真时数据仍可能已变旧。需要判断新鲜度或查看最近的加载错误时，直接用 `GetState` 读取快照。两种读取都不会触发加载。

如果 `Get` 只返回一个值，请先查看[缓存读取 API 迁移](versioning.zh-CN.md#缓存读取-api-迁移)。

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
if err := soroi.Set(client, "greeting", "hello"); err != nil {
	panic(err)
}

if value, ok := soroi.Get[string](client, "greeting"); ok {
	fmt.Println("cached:", value)
}
state := soroi.GetState[string](client, "greeting")
fmt.Println("has data:", state.HasData)
```

```text
cached: hello
has data: true
```

`Set` 保存类型化结果并通知订阅者。`Get[string]` 没有加载函数可供推断，需要写出类型。即使结果为零值也要检查 `ok`。`GetState` 还会返回 `Stale`、`Fetching` 和 `Err`。这三个操作都在本地完成。

<details>
<summary>完整示例 · main.go</summary>

```go
package main

import (
	"fmt"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main reads a cached value and inspects its query state.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	if err := soroi.Set(client, "greeting", "hello"); err != nil {
		panic(err)
	}

	if value, ok := soroi.Get[string](client, "greeting"); ok {
		fmt.Println("cached:", value)
	}
	state := soroi.GetState[string](client, "greeting")
	fmt.Println("has data:", state.HasData)
}
```

</details>

## 容量限制与 LRU 淘汰

下面是一个独立示例。注入时钟可以直接观察时间变化，无需等待。应用中可使用默认时钟。

```go
now := time.Unix(0, 0)
client := soroi.NewClient(soroi.Options{
	StaleTime:  time.Minute,
	MaxEntries: 2,
	MaxAge:     10 * time.Minute,
	Clock:      func() time.Time { return now },
})
defer client.Close()
```

```go
if err := soroi.Set(client, "a", "first"); err != nil {
	panic(err)
}
if err := soroi.Set(client, "b", "second"); err != nil {
	panic(err)
}
_, _ = soroi.Get[string](client, "a")
if err := soroi.Set(client, "c", "third"); err != nil {
	panic(err)
}
```

读取 A 后，B 成为最久没有使用的条目。写入 C 就会淘汰 B。`MaxEntries` 按保留的结果与错误数量限制容量，不按字节数计算。即使值被淘汰，已有订阅仍然存在。

```go
fmt.Println(
	"retained:",
	soroi.GetState[string](client, "a").HasData,
	soroi.GetState[string](client, "b").HasData,
	soroi.GetState[string](client, "c").HasData,
)
now = now.Add(10 * time.Minute)
fmt.Println("over age:", soroi.GetState[string](client, "a").HasData,
	soroi.GetState[string](client, "c").HasData)
```

```text
retained: true false true
over age: false false
```

<details>
<summary>完整示例 · main.go</summary>

```go
package main

import (
	"fmt"
	"time"

	soroi "github.com/Waterkyuu/soroi"
)

// main demonstrates LRU eviction and maximum data age with a deterministic clock.
func main() {
	now := time.Unix(0, 0)
	client := soroi.NewClient(soroi.Options{
		StaleTime:  time.Minute,
		MaxEntries: 2,
		MaxAge:     10 * time.Minute,
		Clock:      func() time.Time { return now },
	})
	defer client.Close()
	if err := soroi.Set(client, "a", "first"); err != nil {
		panic(err)
	}
	if err := soroi.Set(client, "b", "second"); err != nil {
		panic(err)
	}
	_, _ = soroi.Get[string](client, "a")
	if err := soroi.Set(client, "c", "third"); err != nil {
		panic(err)
	}
	fmt.Println(
		"retained:",
		soroi.GetState[string](client, "a").HasData,
		soroi.GetState[string](client, "b").HasData,
		soroi.GetState[string](client, "c").HasData,
	)
	now = now.Add(10 * time.Minute)
	fmt.Println("over age:", soroi.GetState[string](client, "a").HasData,
		soroi.GetState[string](client, "c").HasData)
}
```

</details>

## 新鲜期、闲置回收与最大数据年龄

| 配置 | 示例值 | 到达边界时 |
| --- | --- | --- |
| `StaleTime` | 1 分钟 | `Fetch` 需要刷新，`Get` 仍能读到旧值。时间到了不会自动发请求。 |
| `GCTime` | 5 分钟 | 闲置的条目可以被清理。读取、写入、加载和订阅都会影响闲置时间。 |
| `MaxAge` | 10 分钟 | 即使仍有订阅也不能再读取旧数据。读取不能延长这个期限。 |

示例只配置了第一和第三个时间参数。`StaleTime` 为零时普通结果立即变旧。`GCTime`、`MaxAge` 和 `MaxEntries` 非正时分别关闭对应限制。调用方之前拿到的快照不会被追溯修改。

## 绝对过期时间

在返回 `error` 的函数中，使用参数 `ctx` 和第一段示例的 `client`。加载函数同时返回值和绝对截止时间，实际接入时从同一条持久化记录读取这两个字段。

```go
// In production, obtain both fields from the same persisted record.
savedValue := "restored"
savedExpiresAt := time.Now().Add(time.Minute)
load := func(context.Context) (string, time.Time, error) {
	return savedValue, savedExpiresAt, nil
}
value, err := soroi.FetchWithExpiry(
	ctx,
	client,
	"restored-value",
	load,
)
if err != nil {
	return err
}
_ = value
```

`FetchWithExpiry` 以数据源截止时间为准。还剩十秒新鲜期的记录，恢复后仍只有十秒。未来的截止时间也可以保留降级值及错误。若只想提前加载，使用[预取](query-options.zh-CN.md)。

## 缓存清理与资源释放

| 操作 | 留下什么 |
| --- | --- |
| `client.Cancel(key)` | 取消进行中的加载，保留已有数据和订阅。 |
| `client.Remove(key)` | 移除这个键的结果，已有订阅仍能接收后续变化。 |
| `client.Clear()` | 清空整个客户端的缓存，客户端仍能使用。 |
| `client.Close()` | 结束客户端生命周期，释放它的订阅。 |

键必须可比较，并包含租户和所有会改变结果的参数。类型不匹配时 `Get` 返回 false。可从 `GetState[V](client, key).Err` 检查 `ErrTypeMismatch`，再改用原来的类型或换键。

[基于旧值更新](updates.zh-CN.md) · [刷新陈旧数据](invalidation.zh-CN.md)
