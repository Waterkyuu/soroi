<div align="center">
  <img src="./assets/soroi.webp" alt="soroi" width="700" />
  <h1>soroi</h1>

  <p><a href="./README.md">English</a> | <strong>简体中文</strong></p>

  <p><strong>管理数据查询，请求合并，缓存读写，重试，自动批量处理</strong></p>
  <p>面向 Go 1.22 及以上版本、没有外部依赖的查询客户端</p>
  <p>多个组件共享数据、合并重复请求，并订阅查询状态。</p>

  <p>
    <img src="https://img.shields.io/badge/Go-1.22%2B-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22+" />
  </p>

  <p><a href="#功能">功能</a> · <a href="#安装">安装</a></p>
</div>

![main 与 concurrent-cache-candidates 的八并发 Get、Set 和完整组工作流对比](assets/cache-8-worker-benchmarks.svg)

[查看测试条件与限制](#八并发缓存操作)

## 什么时候使用 soroi

当 Go 应用需要协调数据加载与同步时，可以使用 soroi：复用缓存结果、合并并发请求、批量读取，或在写入后刷新关联查询。

它适用于后端服务、CLI/TUI 应用和后台任务。HTTP 请求、数据库操作或其他加载逻辑由应用提供；soroi 管理这些操作的执行，以及结果如何传递给消费者。

| 应用场景 | soroi 提供的能力 |
| --- | --- |
| 多个处理函数或组件读取同一个用户、配置或资源 | 复用新鲜缓存，合并相同 key 的执行中请求 |
| 列表或聚合查询需要从支持批量接口的后端读取多个对象 | 将不同 key 的加载合并为批次，或通过 `LoadMany` 提交已知的一组 key |
| 写入成功后，需要更新详情并刷新关联列表或统计 | 通过 Mutation 组织缓存更新和失效，并按需等待关联刷新完成 |
| 多处调用需要复用相同的查询 key、加载函数和加载策略 | 通过 `QueryDefinition` 创建可复用定义并共享 `QueryOptions`，通过标签与筛选管理关联查询 |
| 界面或持续运行的任务需要响应加载、结果、错误和刷新 | 订阅类型安全的查询更新，通过诊断事件追踪执行过程 |
| 读取和写入共用一个容量有限的数据库或服务 | 通过共享 `Executor` 限制活动回调与排队工作 |

soroi 在单个进程中维护查询状态和本地结果。需要跨进程复用序列化结果的查询，可以启用可选[共享结果缓存](docs/shared-cache.zh-CN.md)，包括独立的 Redis 适配器。少量本地值只需过期处理时，TTL 缓存可能已经足够。

## 功能

- **类型安全的共享查询**：跨消费者复用缓存结果、合并相同 key 的并发请求，并支持 context 取消。
- **可订阅的查询状态**：读取快照或订阅加载、后台刷新和错误状态，刷新失败后保留仍然可用的数据。
- **多查询订阅**：通过 `Queries` 订阅独立的类型化定义，按输入顺序保留各项状态，并可通过 `QueriesWithCombine` 自定义具有静态类型的组合结果。
- **订阅轮询**：通过固定 `RefetchInterval` 刷新已启用的查询，同 key 共享调度，最后一个已启用的轮询订阅离开后停止调度。
- **分页追加查询**：自动推断类型，按游标追加页，共享累积数据，刷新已加载序列，并在请求失败时保留已有页。
- **可复用的查询定义与加载策略**：共享类型化查询定义，按消费者覆盖新鲜期、重试条件、退避和超时，通过 `Disable` 与 `SetEnabled` 控制自动加载。
- **显式读取与预取**：通过 `Fetch` 等待新鲜结果，通过 `Prefetch` 预热缓存，或通过 `FetchWithExpiry` 保留绝对新鲜期截止时间。
- **缓存策略与生命周期**：用 `Get` 读取保留值，用 `GetState` 查看完整状态。配置新鲜期、不活跃状态回收、LRU 容量和最大数据年龄，取消加载、移除结果并关闭所属资源。
- **原子缓存更新**：通过 `Set` 写入类型化数据，或通过 `Update` 转换已有数据，检测并拒绝并发冲突，避免覆盖其他修改。
- **写入与缓存同步**：订阅写入状态，成功后同步缓存并按需等待关联刷新，分别报告业务写入失败与同步错误。
- **失效与可等待刷新**：使关联查询过期，刷新具有已启用订阅的查询，通过 `InvalidateAndWait` 等待逐 key 结果，并将加载期间的失效合并为有界补刷。
- **查询筛选与标签**：按精确 key、标签和条件选择关联查询，统一用于失效、等待刷新、取消和移除。
- **可选共享结果缓存**：通过独立 Redis 适配器跨进程复用序列化结果，支持 Codec、条件缓存写入和缓存故障回源。
- **跨实例失效**：使远端 key 或标签失效，通过 `WatchShared` 接收通知，使关联本地查询过期或刷新。
- **自动批量加载**：将不同 key 的并发读取合并为批量调用，或通过 `LoadMany` 提交已知 key，支持逐 key 结果与取消。
- **共享执行预算**：跨查询、写入和批次限制回调并发数与 FIFO 队列容量，显式报告过载错误。
- **查询可观测性与诊断事件**：查看缓存命中、请求合并、重试、耗时和清理统计，按 key 订阅加载原因、来源与结果丢弃事件。

## 安装

```sh
go get github.com/Waterkyuu/soroi
```

导入路径为 `github.com/Waterkyuu/soroi`，包名为 `soroi`。需要 Go 1.22 或更新版本，没有外部依赖。

原 `cacheq` 用户升级前请阅读 [v0.3.1 迁移说明](docs/versioning.zh-CN.md#从-cacheq-迁移到-soroi)：模块路径和 Redis 默认前缀均有变化。

## 快速开始

把这个完整程序保存为已导入 soroi 的 Go 模块中的 `main.go`，运行 `go run .`。无需服务器或凭据。

```go
package main

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main gives two components the same query without loading the data twice.
func main() {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()

	var calls atomic.Int32
	load := func(context.Context) (string, error) {
		calls.Add(1)
		return "hello", nil
	}
	queries := []*soroi.QueryHandle[string]{
		soroi.Query(client, "greeting", load),
		soroi.Query(client, "greeting", load),
	}
	for _, query := range queries {
		defer query.Close()
	}
	for i, query := range queries {
		for state := range query.Updates() {
			if state.Err != nil {
				panic(state.Err)
			}
			if state.HasData && !state.Fetching {
				fmt.Printf("component %d: %s\n", i+1, state.Data)
				break
			}
		}
	}
	fmt.Printf("loader calls: %d\n", calls.Load())
}
```

预期输出：

```text
component 1: hello
component 2: hello
loader calls: 1
```

`Query` 后台加载数据。这两个组件会加入同一个正在执行的请求，或复用它的新鲜结果。`Updates()` 提供初始状态和最新变化，慢消费者可能跳过中间状态；用 `Snapshot()` 读取当前状态，不需要订阅而只想等待结果时使用 `Fetch`。

## 使用场景

| 场景 | 搭配方式 | 解决什么问题 |
| --- | --- | --- |
| Bubble Tea / TUI | `Query` + `Updates()` + `tea.Cmd` | 把加载、刷新和错误状态送入消息循环 |
| CLI / 后台任务 | `Fetch` + `Options.Timeout` | 等待结果，同进程复用缓存并限制加载时间 |
| HTTP 处理器 | 共享 `Client` + `Fetch(r.Context(), ...)` | 合并同键并发请求，响应请求取消 |

更新操作成功后用 `Invalidate` 使相关查询失效。HTTP 缓存键要包含影响结果的参数、用户或租户范围。各 API 的具体用法见[查询文档](docs/queries.zh-CN.md)与[失效文档](docs/invalidation.zh-CN.md)。

## HTTP 服务端示例

[限量滑板开售](examples/server/)时，100 个并发请求查询同一款滑板，**只回源 1 次**。两个回源名额占满时，查询未缓存的第三款滑板会收到 503。10 块滑板售罄后，再查 100 次全部返回零库存，无需再次回源。

```sh
go run ./examples/server
```

[启动常驻 HTTP 服务](docs/server.zh-CN.md)，用 curl 查库存、购买一块滑板并核对统计数据。

## Next.js Go 路由示例

[Fractal lab](examples/next/) 向 Next.js 的 `route.go` 发送 10 个请求。首次请求同一张分形图时，soroi 让 Go **只渲染 1 次 PNG**。一分钟内再发一组，10 次请求都会命中缓存。

```sh
cd examples/next
pnpm install --frozen-lockfile
pnpm dev
```

[查看路由实现与计数说明](docs/next.zh-CN.md)。示例使用 Go 1.24+、Node.js 24、pnpm 11 和 Next.js 的实验性 Go 路由。

## MCP 服务端与客户端示例

在 [PR Mission Control](examples/mcp/) 中，两个 MCP 工具共调用 40 次，**只读取一次 CI 报告**。PR #42 通过检查后，一次资源刷新就能更新 100 个本地订阅，PR #43 不受影响。

```sh
cd examples/mcp
go run .
```

[跟踪资源通知从服务端到各个订阅的过程](docs/mcp.zh-CN.md)。示例需要 Go 1.25+，在内存中运行，无需凭据。

## Bubble Tea 终端示例

[Swarm](examples/tui/) 用**一次加载点亮 10,000 个独立订阅**。按空格切换队形，按 X 断开数据源，再按 X 恢复。按 R 让旧响应晚于新队形到达，观察哪一个会留在屏幕上。

```sh
cd examples/tui
go run .
```

![Swarm 的一万盏灯共享一次加载，断源后双螺旋仍在转动](assets/soroi-tui-swarm.gif)

[观看 17 秒录屏（MP4）](assets/soroi-tui-swarm.mp4) · [了解 Bubble Tea 命令](docs/tui.zh-CN.md)。需要 Go 1.26+。

## CLI 示例

[实时比分演示](examples/cli/)中，1 万个订阅追踪 100 场比赛，开场只需**一次批量调用**。比分源断线时，所有观众仍能看到上次的比分。第 42 场补时进球后，只有关注这场比赛的 100 人收到更新。在仓库根目录运行，无需外部服务。

```sh
go run ./examples/cli
```

![Rex 录屏，1 万个订阅共享一次比分批量调用，补时进球只通知 100 人](assets/soroi-cli-matchday.gif)

[观看 12 秒 Rex 录屏（MP4）](assets/soroi-cli-matchday.mp4)

## Wails 桌面示例

[Disk Inspector](examples/wails/) 的五个面板只需**一次目录扫描**。打开第二个窗口，添加一个 100 MB 的样本文件，两个窗口只需再扫描一次就能同步更新。点击 **Play demo**，在 Wails v3 和 React 19 桌面应用中观察缓存命中、失败重试和恢复。

![Disk Inspector 的五个面板共享一次扫描，重试期间保留最新报告](assets/soroi-wails.gif)

[观看 24 秒录屏（MP4）](assets/soroi-wails.mp4) · [运行示例](docs/wails.zh-CN.md)

## 性能压测终端

[运行性能压测终端](benchmarks/console/)，使用百万条记录展示吞吐量、内存分配、缓存命中和实际加载次数。压测工具需要 Go 1.26+。

负载控制、指标契约和 JSON 报告见 [性能压测文档](docs/performance-console.zh-CN.md)。

```sh
cd benchmarks/console
go run .
```

## Redis 示例

[源码与运行说明](examples/redis/)演示共享结果、缓存故障回源、远端标签和跨实例失效通知。示例需要 Go 1.26+ 与本地 Redis 服务。

配置、预期输出与 API 契约见[共享缓存文档](docs/shared-cache.zh-CN.md)和[共享失效文档](docs/shared-invalidation.zh-CN.md)。

## 可复现的 benchmark

### 八并发缓存操作

图中直接比较 **main（[`80738c3`](https://github.com/Waterkyuu/soroi/commit/80738c390ab00e51477ba39f9c4874f67833a882)）**
与 **concurrent-cache-candidates（[`d8fa236`](https://github.com/Waterkyuu/soroi/commit/d8fa236bb62d23cb2bb2dbcbf0e2e5afc6569949)）**，
双方使用完全相同的公共 API 工作负载。main 保持原有实现；候选包含 64 桶及后续缓存优化。

| 场景 | main | 候选 | 配对耗时变化 | 探索性 95% 区间 |
| --- | ---: | ---: | ---: | --- |
| Get | 374.75 | 28.38 | -92.37% | [-92.50%, -92.28%] |
| Set | 305.00 | 36.16 | -88.11% | [-88.35%, -87.23%] |
| 完整组工作流 | 3328.00 | 381.30 | -88.59% | [-89.04%, -87.48%] |

Get、Set 单位为 ns/op，完整组工作流为 ns/次，越低越好。数值为中位数；
变化取各对候选/main 比值的中位数，因此不一定等于表中两列中位数直接相除。
这是八个并发工作者的平均分摊耗时，不是单请求延迟或 P95/P99；各子图独立刻度，均从零开始。

完整缓存流程执行 `Set → Get → Update → Fetch`，并核对最终组通知。
8 个工作者各拥有一个双 key 组，组在计时前建立，两版使用相同的固定 key。
数据已预置，计时期间没有实际源加载 I/O；Get 和变化值 Set 使用互不重叠的工作者 key 范围。

测量环境：Apple M3 Pro、macOS 14.6、Go 1.27.1、`GOMAXPROCS=8`，
1,024 个预置 key、关闭容量限制；每版每项 20 次，每次 2 秒，两版交替配对执行（2026-11-12）。
主机为电池供电，桌面应用仍在活动。三项结果不能证明所有功能和配置均满足回退限制，
本机 macOS 数据也不能代替 Linux 实机性能证据。

[方法、源码身份、不确定性及原始结果](https://github.com/Waterkyuu/soroi-performance-diagnostics/blob/e4519e5537b147c02e19ccffaa37862068a93a9a/experiments/main_candidate_readme/RESULTS.md)
保存在独立诊断仓库，需要该仓库的访问权限。

[业务场景基准](docs/business-benchmarks.zh-CN.md) 测量热点过期、Redis 故障、下游超时和批量读取，
包含回源次数、P95/P99 延迟、成功与拒绝数量、内存分配，以及附带负载条件的实测记录。

对同一份数据**串行读取 100 次**，比较**无缓存、首次加载和缓存命中**，见 [benchmark 文档](benchmarks/benchmarks.zh-CN.md)。主表展示总耗时和实际加载次数，内部开销与并发诊断单独说明。

```sh
go test -run '^$' -bench '^BenchmarkCacheBenefit$' -benchmem -count=3 -cpu=1
```

[独立并发测试](benchmarks/benchmarks.zh-CN.md#独立并发请求测试)固定每批 100 次读取、GOMAXPROCS=4、4 个请求 goroutine，每个读取 25 次，比较同一个 key 与不同 key 的缓存表现。

## 功能文档

在线阅读[中英文文档站](https://waterkyuu.github.io/soroi/)。

| 文档 | 说明 |
| --- | --- |
| [Bubble Tea 终端界面](docs/tui.zh-CN.md) | 让一万盏灯共享队形，丢弃迟到的旧响应 |
| [MCP 服务端与客户端](docs/mcp.zh-CN.md) | 跨工具共享 CI 报告，按资源 URI 刷新本地订阅 |
| [秒杀库存 API](docs/server.zh-CN.md) | 合并热点查询、限制回源并发、发布剩余库存 |
| [HTTP、gRPC 与遥测接入](docs/service-integrations.zh-CN.md) | 可运行的 HTTP 到 gRPC 查询、注入 OpenTelemetry、Prometheus 指标与 HTTP 错误映射 |
| [查询与条件请求](docs/queries.zh-CN.md) | `Query`、`Queries`、有序状态、可选组合、条件开关、刷新、`Fetch` 和 HTTP 加载函数 |
| [分页追加查询](docs/infinite-queries.zh-CN.md) | `InfiniteQuery`、累积页、游标、加载更多与刷新已加载序列 |
| [查询配置](docs/query-options.zh-CN.md) | 共享加载配置、可复用的类型化查询定义、新鲜期、订阅轮询、重试和超时 |
| [统一查询筛选](docs/query-filters.zh-CN.md) | 为失效、等待刷新、取消和删除复用精确键与条件筛选 |
| [查询标签](docs/query-tags.zh-CN.md) | 声明关联查询分组，按标签筛选，管理登记和保留规则 |
| [自动批量加载](docs/batching.zh-CN.md) | 并发 key 组批、通过 LoadMany 加载已知 key、查询 API 集成、逐 key 结果和取消 |
| [缓存与生命周期](docs/cache.zh-CN.md) | 所有缓存读写、配置、自动删除、取消、删除、关闭及错误处理 |
| [共享结果缓存](docs/shared-cache.zh-CN.md) | 可选 Redis 缓存、Codec、原始新鲜期、按 key 失效、条件写入与故障处理 |
| [共享失效通知与标签](docs/shared-invalidation.zh-CN.md) | 跨实例通知、远端标签版本、watcher 生命周期、连接恢复和 Redis 原子标签布局 |
| [失效与刷新](docs/invalidation.zh-CN.md) | 单键、批量、条件失效，可等待刷新及有界补刷 |
| [原子缓存更新](docs/updates.zh-CN.md) | 类型安全的缓存转换、共享只读值、并发冲突和显式重试契约 |
| [写入与关联失效](docs/mutations.zh-CN.md) | 写入状态、可选等待刷新、关联失效及独立的同步错误 |
| [执行并发预算](docs/execution.zh-CN.md) | 共享并发限制、有界 FIFO 队列、过载处理和取消 |
| [可观测性](docs/observability.zh-CN.md) | 缓存命中、请求合并、加载结果与耗时、重试和清理统计 |
| [诊断事件](docs/events.zh-CN.md) | 按 key 记录加载原因与来源、共享加载编号、合并次数、重试、结果丢弃和有界订阅 |
| [Wails 本地后端](docs/wails.zh-CN.md) | 共享目录扫描、跨窗口更新和刷新失败处理 |
| [业务场景基准](docs/business-benchmarks.zh-CN.md) | 可复现的故障与批量场景、实际回源、延迟总体、成功率和资源测量 |

完整集成程序在 `examples`，API 细节见功能文档。缓存值作为共享只读数据使用；修改切片或映射前先复制。不同类型不能复用同一个键。

## 版本与升级规则

soroi 遵循[语义化版本](https://semver.org/spec/v2.0.0.html)。在 `v0` 阶段，补丁版本保持兼容；次版本可能包含破坏性变更，并提供迁移说明。从 `v1` 起，公开 API 的破坏性变更必须升级主版本。核心库目前支持 Go 1.22 及以上版本，示例模块可能要求更高的 Go 版本。

公开 API 边界、弃用策略、Go 版本支持和升级方式见[版本与升级规则](docs/versioning.zh-CN.md)。已发布的版本 tag 不会移动或复用。

## 参与贡献

本地环境、Go 代码规范、测试、文档和 PR 流程见[贡献指南（英文）](CONTRIBUTING.md)。欢迎通过 GitHub Issues 提交 Bug 报告和功能建议。

## 许可证

soroi 使用 [MIT 许可证](LICENSE)。
