# 一千次请求，后端实际做了多少工作？

[English](business-benchmarks.en-US.md)

同一个热点键过期后，1,000 次请求全部成功。共享加载让回源次数从 1,000 降到 1，但 P99 却从 2.377 毫秒升至 2.668 毫秒。等待那次重新加载的调用方仍要承担它的延迟。

## 每次只改变一个条件

[场景实现](../benchmarks/scenarios/scenarios.go)让 32 个工作协程合计发出 1,000 次请求，每个协程等前一次返回后再发下一次。模拟数据源处理一条记录或整批记录都需要 2 毫秒。

| 场景 | Baseline | soroi 方案 |
| --- | --- | --- |
| `hot-expiry` | 每个调用方直接执行数据源 | 预装一个 key，将注入的新鲜度时钟推进到过期边界一次，再以一分钟新鲜期 Fetch 同一 key |
| `redis-outage` | 不限并发的 soroi 不同 key 加载，Redis 失败后回源 | 相同路径，额外共享 MaxConcurrent 8、MaxQueued 0 的 Executor |
| `downstream-timeout` | 不同 key 的 soroi 加载，每个调用方期限为 1 ms | 相同期限，额外使用 MaxConcurrent 8、MaxQueued 0 的 Executor |
| `batching` | 每个不同 key 执行独立回调 | Batcher.Load 收集并发的不同 key，收集窗口为 1 ms，每批最多 64 个 key |

## 把延迟和失败数放在一起看

[原始记录](../benchmarks/business-darwin-arm64.jsonl)来自 2026 年 10 月 27 日，环境为 Apple M3 Pro、Darwin arm64、Go 1.27.1、`GOMAXPROCS=4` 和 Redis 8.10.0。每组重复三次，每个单元格分别取该字段的中位数。

| Scenario | Variant | Source calls | Peak source calls | Success % | Rejected | Timeouts | All P95 ms | All P99 ms | Success P99 ms | Allocated KiB |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| hot-expiry | baseline | 1000 | 32 | 100.0 | 0 | 0 | 2.339 | 2.377 | 2.377 | 276.1 |
| hot-expiry | soroi | 1 | 1 | 100.0 | 0 | 0 | 0.197 | 2.668 | 2.668 | 56.9 |
| redis-outage | baseline | 1000 | 32 | 100.0 | 0 | 0 | 2.617 | 3.125 | 3.125 | 4085.0 |
| redis-outage | soroi | 123 | 8 | 12.3 | 877 | 0 | 2.371 | 2.506 | 2.637 | 1636.2 |
| downstream-timeout | baseline | 1000 | 32 | 0.0 | 0 | 1000 | 1.272 | 1.305 | n/a | 2009.3 |
| downstream-timeout | soroi | 119 | 8 | 0.0 | 871 | 129 | 1.038 | 1.177 | n/a | 1677.2 |
| batching | baseline | 1000 | 32 | 100.0 | 0 | 0 | 2.361 | 2.405 | 2.405 | 247.6 |
| batching | soroi | 32 | 1 | 100.0 | 0 | 0 | 3.643 | 4.085 | 4.085 | 540.5 |

**Redis 中断。** [测试环境](../benchmarks/scenarios/redis.go)在读取前关闭自己创建的 Redis 进程。使用八个执行名额且不排队时，回源并发峰值从 32 降到 8，代价是 877 次读取被拒绝。单看降低的 P99 会漏掉可用性的损失。

**截止时间。** 调用方只等 1 毫秒，数据源需要 2 毫秒。两组都没有成功样本，因此成功请求的 P99 为空。部分调用方在加载函数开始前就已超时。

**批量读取。** 32 次回调完成了全部 1,000 次读取。加入 1 毫秒收集窗口后，成功请求的 P99 升至 4.085 毫秒。选择窗口前，先测量实际后端处理不同批次大小的成本。

## 确认统计范围

`all_p99_ms` 包括拒绝和超时，`success_p99_ms` 只统计成功响应。两者都用最近秩法，从工作协程发起调用时开始计时。`source_calls` 统计进入回调的次数，包含失败尝试。`peak_source_calls` 统计同时执行的回调峰值。

分配增量覆盖整个进程中工作协程执行和清理的开销。调用方数量固定时，响应越慢，请求到达率也越低。评估生产容量时要换成自己的键分布、流量模式与故障模式。

[故障时保护数据源](shared-cache.zh-CN.md#缓存故障期间保护数据源) · [并发限制](execution.zh-CN.md) · [批量读取](batching.zh-CN.md)
