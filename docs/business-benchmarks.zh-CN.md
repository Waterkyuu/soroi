# 业务场景基准测试

[English](business-benchmarks.en-US.md)

在热点键过期、Redis 中断、调用超时和批量读取四种场景下，对比回源次数和请求延迟。

## 运行场景

安装 Go 1.26 或更高版本，确保能从 `PATH` 中找到 `redis-server`，然后在仓库根目录执行以下命令。

```sh
go -C benchmarks/scenarios run .
```

命令向标准输出写入 8 行 JSON，每个场景各有一条 `baseline` 和一条 `soroi` 记录。[Redis 测试环境](../benchmarks/scenarios/redis.go)会自行启动并关闭独立的 Redis 进程来模拟中断。

## 负载配置与对照组

[场景实现](../benchmarks/scenarios/scenarios.go)让 32 个工作协程合计发出 1,000 次请求，每个协程等前一次返回后再发下一次。模拟数据源处理一条记录或整批记录都需要 2 毫秒。

| 场景 | Baseline | soroi 方案 |
| --- | --- | --- |
| `hot-expiry` | 每个调用方直接执行数据源 | 预装一个 key，将注入的新鲜度时钟推进到过期边界一次，再以一分钟新鲜期 Fetch 同一 key |
| `redis-outage` | 不限并发的 soroi 不同 key 加载，Redis 失败后回源 | 相同路径，额外共享 MaxConcurrent 8、MaxQueued 0 的 Executor |
| `downstream-timeout` | 不同 key 的 soroi 加载，每个调用方期限为 1 ms | 相同期限，额外使用 MaxConcurrent 8、MaxQueued 0 的 Executor |
| `batching` | 每个不同 key 执行独立回调 | Batcher.Load 收集并发的不同 key，收集窗口为 1 ms，每批最多 64 个 key |

## 指标定义与统计范围

`all_p99_ms` 包括拒绝和超时，`success_p99_ms` 只统计成功响应。两者都用最近秩法，从工作协程发起调用时开始计时。`source_calls` 统计进入回调的次数，包含失败尝试。`peak_source_calls` 统计同时执行的回调峰值。

对比延迟时，同时查看 `success_rate`、`rejected` 和 `timeouts`。快速拒绝请求可能会拉低整体 P99。没有成功请求时，`success_p99_ms` 为 `null`。

分配增量覆盖整个进程中工作协程执行和清理的开销。调用方数量固定时，响应越慢，请求到达率也越低。评估生产容量时要换成自己的键分布、流量模式与故障模式。

[故障时保护数据源](shared-cache.zh-CN.md#缓存故障期间保护数据源) · [并发限制](execution.zh-CN.md) · [批量读取](batching.zh-CN.md)
