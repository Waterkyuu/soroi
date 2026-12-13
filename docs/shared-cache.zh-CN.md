# 跨实例结果缓存

[English](shared-cache.en-US.md)

两个实例都要读取 Alice 的资料。A 刚查过数据库，B 的本地缓存还是空的。让 B 直接复用这份结果，观察数据库是否还会收到第二次请求。

## 示例环境

核心包支持 Go 1.22+。本例还需要 Go 1.26+、独立适配器 `github.com/Waterkyuu/soroi/store/redis` 和 `github.com/redis/go-redis/v9`。将适配器导入为 `redistore`。已有项目可直接依赖这两个模块。

准备一个监听 `127.0.0.1:16379` 的可写临时 Redis 实例，允许执行 Lua 脚本。完整程序只重置 `soroi-quickstart` 前缀下的演示键。[Redis 示例目录](../examples/redis/)提供本地服务的启动方式。

<a id="两个-client-的最小示例"></a>

## 跨客户端缓存复用

A 和 B 分别持有自己的客户端。A 首次加载后，B 从 Redis 中读取同一份结果。

```text
A: Alice, source calls: 1
B: Alice, source calls: 1
shared hits: 1
```

对照最后两行看。数据源调用次数停在 1，共享命中次数变成 1。跨进程传递的是序列化后的 `User`。每个客户端仍然持有自己的查询状态和订阅。

```go
// User contains the profile fields shared between service instances.
type User struct {
	// Name is the user's display name.
	Name string
}
```

## Redis 存储适配器

将上面的 `User` 声明放在包级别。以下片段依次放在同一个 `main` 函数中。先创建连接，再将它交给适配器。生产环境应使用独立前缀。

```go
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()

// The application owns the Redis connection and closes it at shutdown.
remote := redis.NewClient(&redis.Options{
	Addr: "127.0.0.1:16379", ContextTimeoutEnabled: true,
	DialTimeout: time.Second, ReadTimeout: time.Second,
	WriteTimeout: time.Second, MaxRetries: -1,
})
defer func() { _ = remote.Close() }()
if err := remote.Ping(ctx).Err(); err != nil {
	panic(err)
}
// Store adapts the borrowed connection to soroi operations in this namespace.
store, err := redistore.New(remote, redistore.Options{Prefix: "soroi-quickstart"})
if err != nil {
	panic(err)
}
```

`Ping` 验证连接。`redistore.New` 将连接包装为 `SharedStore`。连接由应用持有，在两个本地客户端关闭之后再释放。

## 共享缓存标识与序列化格式

两个实例使用相同的共享键和编码格式。`TTL` 限制这条记录在 Redis 中的有效期。

```go
shared, err := soroi.NewSharedCache(store, soroi.SharedCacheOptions[User]{
	// Key identifies this tenant's user profile across service instances.
	Key: "tenant:42:user:7:v1",
	// Format must match the schema and encoding expected by every reader.
	Format: "user.json.v1",
	// TTL caps shared freshness and retention from source completion.
	TTL: 5 * time.Minute,
	// Timeout bounds each store call, not the source Fetcher.
	Timeout: 200 * time.Millisecond,
})
if err != nil {
	panic(err)
}
```

共享键包含租户、用户和结构版本。`Format` 标识编码格式。复用同一个键的客户端必须对结果内容和编码方式达成一致。即使接收方允许更旧的数据，TTL 仍会限制复用时间。

## 查询定义与共享缓存绑定

示例先清除演示记录以保证第一次读取能复现。应用中省略重置步骤。把计数器放进加载函数，只有两层缓存都无法满足请求时才计数。

```go
if err := shared.Invalidate(ctx); err != nil {
	panic(err)
}
var source atomic.Value
source.Store(User{Name: "Alice"})
var calls atomic.Int64
// Definition connects the shared rules to a local query identity and source.
definition, err := soroi.QueryDefinition("tenant:42:user:7", func(context.Context) (User, error) {
	calls.Add(1)
	return source.Load().(User), nil
})
if err != nil {
	panic(err)
}
definition.Shared = shared
```

```go
a := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
b := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer a.Close()
defer b.Close()

first, err := definition.Fetch(ctx, a)
if err != nil {
	panic(err)
}
fmt.Printf("A: %s, source calls: %d\n", first.Name, calls.Load())

second, err := definition.Fetch(ctx, b)
if err != nil {
	panic(err)
}
fmt.Printf("B: %s, source calls: %d\n", second.Name, calls.Load())
fmt.Printf("shared hits: %d\n", shared.Stats().Hits)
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
	redistore "github.com/Waterkyuu/soroi/store/redis"
	"github.com/redis/go-redis/v9"
)

// User contains the profile fields shared between service instances.
type User struct {
	// Name is the user's display name.
	Name string
}

// main demonstrates a source read followed by reuse in a separate local Client.
func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// The application owns the Redis connection and closes it at shutdown.
	remote := redis.NewClient(&redis.Options{
		Addr: "127.0.0.1:16379", ContextTimeoutEnabled: true,
		DialTimeout: time.Second, ReadTimeout: time.Second,
		WriteTimeout: time.Second, MaxRetries: -1,
	})
	defer func() { _ = remote.Close() }()
	if err := remote.Ping(ctx).Err(); err != nil {
		panic(err)
	}
	// Store adapts the borrowed connection to soroi operations in this namespace.
	store, err := redistore.New(remote, redistore.Options{Prefix: "soroi-quickstart"})
	if err != nil {
		panic(err)
	}

	// Bind one User record's identity and caching rules to the Redis adapter.
	// Construction validates configuration without reading or writing Redis.
	shared, err := soroi.NewSharedCache(store, soroi.SharedCacheOptions[User]{
		// Key identifies this tenant's user profile across service instances.
		Key: "tenant:42:user:7:v1",
		// Format must match the schema and encoding expected by every reader.
		Format: "user.json.v1",
		// TTL caps shared freshness and retention from source completion.
		TTL: 5 * time.Minute,
		// Timeout bounds each store call, not the source Fetcher.
		Timeout: 200 * time.Millisecond,
	})
	if err != nil {
		panic(err)
	}
	// Reset only this demonstration record so repeated runs have the same output.
	if err := shared.Invalidate(ctx); err != nil {
		panic(err)
	}

	// A concurrency-safe in-memory source stands in for a database or API.
	var source atomic.Value
	source.Store(User{Name: "Alice"})
	var calls atomic.Int64
	// Definition connects the shared rules to a local query identity and source.
	definition, err := soroi.QueryDefinition("tenant:42:user:7", func(context.Context) (User, error) {
		calls.Add(1)
		return source.Load().(User), nil
	})
	if err != nil {
		panic(err)
	}
	definition.Shared = shared

	// Both Clients use the same shared configuration and keep separate local results.
	a := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	b := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer a.Close()
	defer b.Close()

	first, err := definition.Fetch(ctx, a)
	if err != nil {
		panic(err)
	}
	fmt.Printf("A: %s, source calls: %d\n", first.Name, calls.Load())

	second, err := definition.Fetch(ctx, b)
	if err != nil {
		panic(err)
	}
	fmt.Printf("B: %s, source calls: %d\n", second.Name, calls.Load())
	fmt.Printf("shared hits: %d\n", shared.Stats().Hits)
}
```

</details>

## 共享记录的新鲜期

B 接收到的记录沿用 A 的数据源完成时间。下表以一分钟的本地新鲜期为例。

| 时间 | 看到的结果 |
| --- | --- |
| 12:00:00 | A 读取数据源。本地新鲜期一分钟，Redis TTL 五分钟。 |
| 12:00:30 | B 读到 Alice，还剩 30 秒新鲜期。 |
| 12:01:00 | B 再次需要新鲜数据。Redis 记录可能还在，但根据当前策略，数据源时间戳已经太旧。 |

## 写入后的跨实例读取

在完整示例的 `main` 末尾追加以下代码。先模拟数据库提交，再用 `definition.InvalidateShared(ctx, a)` 使 Redis 记录和 A 的本地查询失效。B 在一分钟内再次读取。

```go
source.Store(User{Name: "Bob"})
if err := definition.InvalidateShared(ctx, a); err != nil {
	panic(err)
}
updated, err := definition.Fetch(ctx, a)
if err != nil {
	panic(err)
}
cached, err := definition.Fetch(ctx, b)
if err != nil {
	panic(err)
}
fmt.Printf("after write: A=%s B=%s source calls=%d\n", updated.Name, cached.Name, calls.Load())
```

```text
after write: A=Bob B=Alice source calls=2
```

B 没有监听失效通知，仍会命中自己的本地缓存。即使 A 已经把 Bob 写回 Redis，B 也能继续读到 Alice。若其他实例需要尽快发现变更，使用[失效监听](shared-invalidation.zh-CN.md#失效监听与缓存预热)。

`Set` 只更新一个客户端。不同进程同时冷启动时仍可能分别回源。

<a id="缓存故障期间保护数据源"></a>

## 缓存故障与回源保护

Redis 超时会把原本能命中的请求变成数据库读取。用 `SharedCacheOptions.Timeout` 限制单次存储操作，再用 [Executor](execution.zh-CN.md) 限制回源并发。假设 Redis 连接已关闭，第一次回源占满了唯一的执行名额。本地缓存仍能命中，第二个未缓存的键被拒绝。

以下输出来自独立的[故障保护示例](../examples/redis/failure_protection/)，它使用已关闭的连接模拟故障，无需停止临时 Redis。

```text
local hit: cached
second rejected: true
first: loaded
source calls: 1
rejected: 1
shared read errors: 1
```

分别查看 `shared.Stats()` 与 `client.Stats()`。`ReadErrors` 记录共享读取失败，`WriteConflicts` 可能意味着加载期间发生失效。数据源读取成功并不保证结果已经写入远端。

## 共享缓存统计与回源诊断

`shared.Stats()` 返回的 `SharedStats` 覆盖使用这份共享缓存的所有客户端。本地命中不会改变这些计数。可以在请求前后各取一次快照。

| 增长的计数 | 排查方向 |
| --- | --- |
| `Misses`、`DecodeErrors` | 记录可能缺失、过旧或格式不兼容。解码失败时先核对 `Format` 和编解码器。 |
| `Bypasses` | 失效或强制刷新可能主动跳过共享数据。 |
| `EncodeErrors`、`WriteErrors` | 第一个客户端能返回加载结果，第二个客户端却无法复用它。 |
| `InvalidationErrors` | 检查失效调用返回的错误。恢复后 `LastError` 仍保留最近一次失败。 |

`NewSharedCache` 在访问存储前校验配置。存储为 nil、键或格式为空、TTL 非正或超时为负时，会返回 `ErrInvalidSharedCache`。

## 共享缓存配置

### 查询标识与序列化

| 字段 | 用途 | 必填或默认值 | 使用约束 |
| --- | --- | --- | --- |
| `Definition.Key` | 当前 Client 内的查询身份 | 必填 | 使用受支持的可比较值，包含影响结果的租户、权限和参数；相同 key 使用一致的结果类型和加载配置 |
| `Definition.Shared` | 将查询连接到共享缓存 | 默认 `nil`，只使用本地缓存 | `SharedCache[V]` 的 `V` 与查询结果类型一致 |
| `SharedCacheOptions.Key` | 跨实例共享记录的身份 | 必填非空字符串 | 不会从本地 key 自动生成；示例为 `tenant:42:user:7:v1` |
| `SharedCacheOptions.Format` | 结果的数据结构和编码版本 | 必填非空字符串 | 示例为 `user.json.v1`；不兼容升级应同时使用新的共享 key |
| `SharedCacheOptions.Codec` | 对结果编码和解码 | 默认 `JSONCodec[V]` | JSON 只保留可序列化字段；自定义 `Codec[V]` 的方法必须支持并发调用 |

`Key` 决定“是不是同一份数据”，`Format` 决定“如何解释这份数据”。两个不兼容的调用方共用一个 key，即使 Format 不同，也会互相替换记录并反复回源。不要把 Format 校验当作数据迁移。

默认 JSON 支持可编码的零值、空值和 nil；缓存的 nil 仍然是有效结果。未导出字段、函数、channel 和指针身份不会被保留。共享 key 不应包含密钥，也不应依赖指针地址或任意值的 `fmt.Sprint` 输出。

### 新鲜期与超时

| 字段 | 用途 | 必填或默认值 | 使用约束 |
| --- | --- | --- | --- |
| `Options.StaleTime` | 允许复用数据源结果的新鲜时长 | 默认 `0`，立即 stale | 要复用共享记录，需为 Client 或查询消费者配置正值；示例为 1 分钟 |
| `SharedCacheOptions.TTL` | 共享结果从数据源加载完成起的最长新鲜期和存储时长 | 必填正时长 | 示例为 5 分钟；命中不续期 |
| `SharedCacheOptions.Timeout` | 每次共享存储调用的超时 | `0` 使用 1 秒；负值无效 | 示例为 200 毫秒；不控制 Fetcher 的超时 |

例如，A 在 12:00:00 从数据源读取 Alice。B 在 12:00:30 命中 Redis，`StaleTime` 为 1 分钟，则 B 只新鲜到 12:01:00，不会从命中时间重新计时。即使这条 Redis 记录的 TTL 还有剩余，此后也不能将它作为新鲜结果复用。如果 `StaleTime` 为 10 分钟而共享 TTL 为 5 分钟，新鲜期仍在 12:05:00 截止。

`GCTime` 和容量淘汰只管理本地缓存，不删除 Redis 记录。`MaxAge` 从本地安装结果时计时，也可能提前删除本地数据；它不是从数据源读取起计算的数据年龄保证。详见[缓存与生命周期](cache.zh-CN.md)。

`Timeout` 分别约束每次存储调用，不是整个查询的总耗时。请求 context 和查询的超时策略仍控制加载生命周期。为 go-redis 同时配置 context、连接、读写和重试预算；示例启用了 `ContextTimeoutEnabled`，并通过 `MaxRetries: -1` 禁用驱动重试。

### Redis 命名空间与可选能力

| 字段 | 用途 | 必填或默认值 | 使用约束 |
| --- | --- | --- | --- |
| `redistore.Options.Prefix` | 隔离应用或环境的 Redis 命名空间 | 空值使用 `soroi` | 不允许 `{` 或 `}`；生产项目使用自己的命名空间 |
| `redistore.Options.EnableNotifications` | 发布失效事件并允许 watcher 订阅 | 默认 `false` | 需要额外的 Pub/Sub 权限；所有发布方都应启用 |
| `redistore.Options.EnableTags` | 启用跨 key 的远端标签失效 | 默认 `false` | 使用独立的数据布局；一个命名空间集中在一个 Cluster slot |
| `SharedCacheOptions.ShareTags` | 将 `Definition.Tags` 登记到远端 | 默认 `false` | 要求存储启用标签能力；仍会遵守同一共享记录上已登记的标签 |

通知和标签的接入示例、权限、watcher 清理及 Cluster 取舍见[共享失效通知与标签](shared-invalidation.zh-CN.md)。

## 行为与限制

- 读取顺序为本地新鲜结果、Redis 新鲜记录、数据源。新启动的强制刷新或失效刷新跳过 Redis 数据，但仍读取版本以约束后续写入。如果同 key 已经在加载，刷新仍加入现有加载，不会重启或升级它。刷新失败后的新加载继续绕过共享数据，直到成功加载或本地写入替换失效状态。
- 共享读取保留原始数据源完成时间。命中不延长 TTL；共享新鲜期结束不等于立即删除本地旧数据。跨机器应合理同步时钟，时间晚于读取方当前时间的记录按未命中处理。
- 某次加载取得共享版本后，如果记录在写回前被失效，这次加载不能把旧结果重新写回 Redis。被拒绝的写入增加 `WriteConflicts`；成功的数据源结果仍可返回，但本地结果保持 stale。这个保护不替应用排序数据库事务，也不解决同一版本内多个加载的完成顺序。
- 同 key 请求合并只发生在单个 Client 内，没有跨实例的分布式锁。多个实例同时未命中时，可能同时回源。共享缓存也不保存查询错误、订阅或持久化查询状态。
- `Set`、`Update` 只修改本地数据，不自动写入 Redis。`Get`、`GetState` 和 `Snapshot` 不读取 Redis；`Remove`、`Clear`、GC 和 `Client.Close()` 不删除共享记录或发布失效事件。
- 默认 Redis 布局为每个共享 key 保存一条会过期的数据 key 和一条不设置 TTL 的版本元数据 key。即使数据过期，元数据仍占空间，应按查询身份数量规划容量。丢失元数据后，下一次读取会创建新版本并丢弃孤立数据。
- 适配器使用原子 Lua 脚本，默认布局把同一记录的物理 key 放在同一个 Cluster slot。测试使用单机 Redis，不覆盖真实 Cluster 或 Sentinel 故障切换。旧快照恢复或故障切换丢失已确认写入时，不提供超出 Redis 本身的持久性保证。
- 存储和 Codec 调用在 Client 锁外执行；Executor 的一个槽覆盖整次加载。共享缓存故障本身不触发查询重试，数据源错误仍遵守查询重试策略。取消是协作式的，驱动和 Fetcher 都需要响应 context。
