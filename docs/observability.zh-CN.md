# 客户端统计与可观测性

[English](observability.en-US.md)

页面打开两次，都显示同一句欢迎语。请求日志里有两次读取。用客户端计数器判断第二次究竟做了多少工作。

## 同键查询与缓存复用

两次读取使用同一个客户端和查询键，以便单独观察缓存命中对加载次数的影响。

```go
client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
defer client.Close()
load := func(context.Context) (string, error) {
	return "hello", nil
}
for i := 0; i < 2; i++ {
	if _, err := soroi.Fetch(
		context.Background(),
		client,
		"greeting",
		load,
	); err != nil {
		panic(err)
	}
}
```

一分钟的新鲜期让第二次读取在本地完成，两次调用都能拿到结果。

## 缓存命中与加载统计

`client.Stats()` 返回统计快照。将命中、未命中、加载次数与缓存条目数放在一起，就能区分读取次数与实际加载次数。

```go
state := client.Stats()
fmt.Printf(
	"hits=%d misses=%d loads=%d entries=%d\n",
	state.CacheHits,
	state.CacheMisses,
	state.Loads,
	state.CacheEntries,
)
```

```text
hits=1 misses=1 loads=1 entries=1
```

第一次未命中，触发一次加载，得到一条缓存。第二次命中并复用它。如果第二个调用方在第一次加载期间到达，统计会变成两次未命中、一次 `MergedRequests` 和一次 `Loads`。

<details>
<summary>完整示例 · main.go</summary>

```go
package main

import (
	"context"
	"fmt"
	"time"

	soroi "github.com/Waterkyuu/soroi"
)

// main demonstrates one load followed by a fresh cache hit.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	load := func(context.Context) (string, error) {
		return "hello", nil
	}
	for i := 0; i < 2; i++ {
		if _, err := soroi.Fetch(
			context.Background(),
			client,
			"greeting",
			load,
		); err != nil {
			panic(err)
		}
	}
	state := client.Stats()
	fmt.Printf(
		"hits=%d misses=%d loads=%d entries=%d\n",
		state.CacheHits,
		state.CacheMisses,
		state.Loads,
		state.CacheEntries,
	)
}
```

</details>

## 区间统计与命中率

在操作前后各取一次快照。沿用前面的客户端和加载函数，若仍在一分钟内，下面这次额外读取会多一次命中。没有请求时应跳过除法。

```go
before := client.Stats()
if _, err := soroi.Fetch(context.Background(), client, "greeting", load); err != nil {
	panic(err)
}
after := client.Stats()
hits := after.CacheHits - before.CacheHits
misses := after.CacheMisses - before.CacheMisses
if total := hits + misses; total > 0 {
	fmt.Printf("%.1f%%\n", 100*float64(hits)/float64(total))
}
```

这些数字覆盖共享此客户端的所有调用方。`CacheEntries` 表示当前大小，直接看绝对值。要知道实际发出多少次 SQL 或 HTTP 请求，应在执行 I/O 的回调中计数。多个键可能只对应一次批量请求。

## 指标解读与问题诊断

| 现象 | 先检查 |
| --- | --- |
| 命中率低，回源却很少 | `MergedRequests` 和每批键数 |
| `Loads` 没变，请求量却变大 | `Retries` 以及回调内的实际请求数 |
| 某个键总在重新加载 | [按键筛选诊断事件](events.zh-CN.md) |

## 统计字段

| 字段 | 含义 |
| --- | --- |
| `CacheHits` | 合法的非强制 `Fetch`、`FetchWithExpiry`、`Prefetch` 调用，以及创建启用的 `Query` 或从禁用变为启用时，复用了新鲜数据 |
| `CacheMisses` | 上述操作没有新鲜数据，每次调用或启用转换只计一次，包括返回 `ErrNoFetcher` 的情况 |
| `MergedRequests` | 加入已有加载的调用或启用消费者数；原所有者取消后需要替代加载，也不会把同一个调用重复计数 |
| `Loads` | 启动的共享加载次数，包括手动 `Refetch` 和失效后自动刷新；重试属于同一次加载 |
| `LoadSuccesses` | 最终无错误的已完成加载次数 |
| `LoadFailures` | 最终有错误的已完成加载次数，不包含取消和截止时间错误 |
| `LoadCancellations` | 以取消或截止时间错误结束的加载次数；只取消一个等待者不等于取消共享加载 |
| `Retries` | 实际执行的追加加载尝试次数；等待重试时取消不计入 |
| `TotalLoadDuration` | 已完成加载的总耗时，包括调度、重试等待和取消；使用独立于 `Options.Clock` 的耗时时钟 |
| `CacheEntries` | 当前保留的结果和错误条数，不含空类型元数据；尚未被缓存操作发现的超龄值仍计入 |
| `LRUEvictions` | 为满足 `MaxEntries` 而淘汰的结果或错误条数 |
| `GCCollections` | 被闲置缓存定时器清理的键数 |
| `AgeExpirations` | 缓存操作发现达到 `MaxAge` 后清理的值数，每个写入值只计一次 |

## 统计范围与计数规则

`Get`、`GetState`、查询对象的 `Snapshot()`、创建禁用查询，以及非法参数或开始时已取消的调用，不计入缓存命中和未命中。带错误的新鲜兜底值仍算命中。创建启用查询时发现旧数据算未命中，即使仍能展示旧值。手动 `Refetch` 和失效刷新计入加载次数，不增加命中或未命中次数。

运行中的请求已经计入 `Loads`，但结果分类和耗时在结束时才计入。被取消或脱离缓存的加载仍会统计，即使结果没有写入缓存；`Close` 后，之前启动的请求完成时仍可能更新计数。手动 `Remove` 和 `Clear` 不增加按清理原因分类的计数。
