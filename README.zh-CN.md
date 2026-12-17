<div align="center">
  <img src="./assets/soroi-ribbon.png" alt="Soroi" width="160" />

  <h1>Soroi</h1>
  <p lang="ja"><em>[揃い（そろい）]</em></p>

  <p><strong>管理数据查询、请求去重、缓存读写、重试与自动批处理</strong></p>
  <p>面向 Go 1.22 及以上版本的类型安全查询客户端，核心库零外部依赖</p>
  <p>让多个组件共享数据，合并重复请求，订阅查询状态变化。</p>

  <p>
    <a href="https://waterkyuu.github.io/soroi/zh-CN/"><img src="https://img.shields.io/badge/Docs-soroi-ff8c1a.svg" alt="Docs"/></a>
    <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT License"/></a>
    <a href="https://pkg.go.dev/github.com/Waterkyuu/soroi"><img src="https://pkg.go.dev/badge/github.com/Waterkyuu/soroi.svg" alt="Go Reference"/></a>
  </p>
  <p><a href="./README.md">English</a> · <strong>简体中文</strong> · <a href="./README.ja-JP.md">日本語</a> · <a href="./README.ko-KR.md">한국어</a> · <a href="./README.es-ES.md">Español</a> · <a href="./README.fr-FR.md">Français</a></p>
  <p><a href="#功能">功能</a> · <a href="#安装">安装</a></p>
</div>

![性能压测终端](./assets/soroi-benchmark-console.gif)

## 安装

```sh
go get github.com/Waterkyuu/soroi
```

## 为什么用 soroi？

如果你喜欢 tanstack query 的查询状态管理、singleflight 的请求合并、otter 的内存缓存、dataloader 的批量加载、retry-go 的重试退避，或 semaphore 的并发控制，你也会喜欢 soroi ❤️。

它是一个快速、强大且轻量的一体化 Go 查询库，提供丰富的工具，帮你管理应用中的数据查询、失败重试、请求合并、轮询和自动刷新。

| 库 | 主要做法 | soroi 中的对应能力 |
| --- | --- | --- |
| tanstack query | 管理查询、写入和后台刷新 | `Query` 让多个订阅者共享状态，`Mutation` 可在写入成功后刷新关联查询。 |
| singleflight | 同一个键的并发调用共享一次执行 | `Fetch` 和 `Query` 同时请求同一个键时，只触发一次加载。 |
| otter v2 | 自动加载、刷新和清理过期数据 | `StaleTime` 控制新鲜期，`MaxAge` 限制数据年龄，`GCTime` 清理闲置条目。 |
| ristretto | 按成本预算管理缓存准入和淘汰 | `MaxEntries` 按条目数限制容量，使用 LRU 淘汰。 |
| dataloader | 将多次单键查询合并为一次批量查询 | `Batcher` 合并不同键的请求，`LoadMany` 按输入顺序返回结果。 |
| gocache | 将多个缓存存储串联起来 | 通过 `SharedStore` 将本地缓存与 Redis 等共享存储配合使用。 |
| retry-go | 为失败的操作设置重试和退避策略 | `RetryIf` 指定哪些错误可以重试，`RetryDelay` 控制重试间隔。 |
| semaphore | 限制同时访问资源的任务数 | `Executor` 同时限制并发数和排队数。 |

一条商品链接被分享后，许多人同时打开同一个详情页。Go 服务按 SKU 合并请求，只查一次商品目录。后续访客可以直接复用缓存中的商品介绍和规格。

### 性能

[v0.4.0 基准测试](https://github.com/Waterkyuu/soroi/releases/tag/v0.4.0)采用默认缓存策略，使用 8 个并发 worker，分别测试预热后的缓存命中读取和覆盖写入。

| 操作 | 1 个热点键 | 1,024 个键 |
| --- | ---: | ---: |
| 读取 (`Get`) | **3.561 ns/op** (280.82 M ops/s) | **5.8815 ns/op** (170.02 M ops/s) |
| 写入 (`Set`) | **203.55 ns/op** (4.91 M ops/s) | **42.56 ns/op** (23.50 M ops/s) |

<sub>Apple M3 Pro · Go 1.27.1 · 每项测试运行 4 次，每次 300 ms，取中位数。表中速率为 8 个 worker 的总吞吐量。</sub>

## 功能

### 查询与订阅

- [类型安全与请求合并](./docs/queries.zh-CN.md) — 一个客户端管理多种结果类型。同键并发请求共享一次加载，调用方可通过 `context` 取消等待。
- [查询状态](./docs/queries.zh-CN.md) — 用 `Snapshot()` 读取当前状态，用 `Updates()` 订阅加载、刷新和错误。刷新失败时保留仍可用的数据。
- [多查询订阅](./docs/queries.zh-CN.md) — `Queries` 按输入顺序返回各项状态，`QueriesWithCombine` 将它们组合成自定义类型。
- [订阅轮询](./docs/query-options.zh-CN.md#订阅轮询) — 同键订阅共享最短的正数 `RefetchInterval`。已有加载时跳过本轮，最后一个启用轮询的订阅退出后停止调度。
- [无限查询](./docs/infinite-queries.zh-CN.md) — `InfiniteQuery` 按游标追加分页，支持刷新已加载的页面，失败时保留已有数据。
- [可复用查询定义](./docs/query-options.zh-CN.md) — `QueryDefinition` 复用键、加载函数和选项，`Disable` 与 `SetEnabled` 控制自动加载。
- [重试与超时](./docs/query-options.zh-CN.md) — 通过 `QueryOptions` 为不同调用方设置重试条件、退避策略和超时时间。
- [自动批处理](./docs/batching.zh-CN.md) — `Batcher` 合并不同键的并发请求。`LoadMany` 批量提交已知的键，按输入顺序返回每项结果。

### 缓存与同步

- [读取与预取](./docs/cache.zh-CN.md) — `Fetch` 获取新鲜数据，`Prefetch` 预热缓存，`FetchWithExpiry` 保留数据源指定的绝对到期时间。
- [缓存读写](./docs/cache.zh-CN.md) — `Get` 读取缓存值，`GetState` 查看完整状态，`Set` 写入新值并通知订阅者。
- [容量与生命周期](./docs/cache.zh-CN.md) — `MaxEntries` 按 LRU 淘汰，`StaleTime` 控制新鲜期，`MaxAge` 限制数据年龄，`GCTime` 回收闲置状态。
- [原子更新](./docs/updates.zh-CN.md) — `Update` 基于已有值计算新值。发生并发冲突时返回 `ErrUpdateConflict`，保留较新的结果。
- [写入与同步](./docs/mutations.zh-CN.md) — `Mutation` 跟踪写入状态，成功后同步缓存，可等待关联刷新完成，并区分写入错误与同步错误。
- [失效与刷新](./docs/invalidation.zh-CN.md) — `Invalidate` 标记数据过期并刷新有活跃订阅的查询。`InvalidateAndWait` 等待并返回每个键的刷新结果。
- [查询标签](./docs/query-tags.zh-CN.md) — 用同一个标签关联详情、列表和统计，一次操作即可刷新多个键，各自的缓存仍然独立。
- [查询筛选](./docs/query-filters.zh-CN.md) — `QueryFilter` 按键、标签或自定义条件批量失效、等待刷新、取消加载或移除缓存。
- [共享结果缓存](./docs/shared-cache.zh-CN.md) — 可选的 Redis 适配器支持跨进程复用、编解码和条件写入。缓存故障时可回源读取。
- [跨实例失效](./docs/shared-invalidation.zh-CN.md) — 按远端键或标签触发失效，其他实例通过 `WatchShared` 接收通知并更新本地查询。

### 并发控制与可观测性

- [Executor 并发限制](./docs/execution.zh-CN.md) — 查询、写入和批处理共享 `Executor`。`MaxConcurrent` 限制执行数，`MaxQueued` 限制 FIFO 队列长度，超出时返回 `ErrQueueFull`。
- [可观测性](./docs/observability.zh-CN.md) — `client.Stats()` 汇总缓存命中、请求合并、加载耗时、失败、重试和清理次数。
- [诊断事件](./docs/events.zh-CN.md) — `SubscribeEvents` 按键追踪加载原因、数据来源、请求合并和旧结果被丢弃的原因。

## 快速上手

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main shares one client across two queries with different result types.
func main() {
	ctx := context.Background()
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()

	loadName := func(context.Context) (string, error) {
		fmt.Println("loading name")
		return "Retro", nil
	}
	loadStock := func(context.Context) (int, error) {
		fmt.Println("loading stock")
		return 10, nil
	}

	for range 2 {
		name, err := soroi.Fetch(ctx, client, "retro:name", loadName)
		if err != nil {
			log.Fatal(err)
		}
		stock, err := soroi.Fetch(ctx, client, "retro:stock", loadStock)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s · %d in stock\n", name, stock)
	}
}
```

```text
loading name
loading stock
Retro · 10 in stock
Retro · 10 in stock
```

同一个客户端同时管理 `string` 和 `int` 两种结果。每个键对应一种结果类型，`Fetch` 从加载函数推断类型。第二轮查询全部命中缓存。

## 哪里可以用 soroi？几乎任何地方！

以下所有示例都在 [`examples`](./examples/) 目录中。

### 桌面应用

<sub>本示例使用 MyGo v1.0.0-beta.10 构建桌面应用。</sub>

#### 分页缓存

每页都有独立的查询键，例如 `projects/page/1`。依次打开第 1、2 页，数据源收到两次请求。返回第 1 页，或退出列表再重新进入，`Snapshot()` 都能立即显示缓存的项目列表，**Source requests 始终停在 2**。

![分页缓存](./assets/soroi-mygo-cache.gif)

#### 按标签自动刷新

项目详情和待审核数量使用不同的查询键，但共享 `project:northstar` 标签。点击 **Approve project** 后，应用只需调用一次 `Invalidate`。两张卡片在后台刷新期间继续显示旧数据，随后项目状态从 **In review** 变为 **Approved**，待审核数量从 **1 降到 0**。

![按标签自动刷新](./assets/soroi-mygo-auto-refresh.gif)

#### 跨视图请求合并

项目概览、项目选择器和快速预览分别订阅 `projects/page/1`。第一个视图发起请求，另外两个视图加入这次加载。三个视图同时拿到结果，`client.Stats()` 记录到 **2 次合并、1 次加载**。

![跨视图请求合并](./assets/soroi-mygo-request-merging.gif)

### 移动端

<sub>Fyne v2.8.3 手机预览 · 示例时刻表</sub>

在 [Kumo Rail](./examples/mobile/) 查看从藤泽到镰仓的车次。滑到列表底部，`soroi.InfiniteQuery` 自动加载接下来的五班车。点开 **09:00** 这班车，收藏后返回，星标已经亮了。列表停在刚才的位置，无需重新加载。

<img src="./assets/soroi-mobile.gif" width="380" alt="滑动加载去镰仓的车次，收藏 09:00 的列车，返回原来的浏览位置" />

#### 实时搜索目的地

<sub>Fyne 手机预览 · 实时查询 Open-Meteo</sub>

在[目的地选择器](./examples/mobile/search/)里从 **Kama** 输入到 **Kamaku**，再补全为 **Kamakura**。前两次 HTTP 请求都已发出，改词后 `Client.Cancel` 依次取消了它们。第三次返回 **200 OK**，再次搜索 **Kamakura** 直接命中缓存。[查看录屏事件记录](./assets/soroi-mobile-search.csv)。

<img src="./assets/soroi-mobile-search.gif" width="380" alt="三次 HTTP 请求中两次取消、一次成功，重复搜索命中缓存" />

### TUI

#### [GitHub Actions 监控台](./examples/tui/github_action/)

同时监控 6 个 Go 和 6 个 Rust 仓库。启动时，soroi 的 `Executor` 让 **3 个请求**访问 GitHub API，其余 **9 个排队**。每完成一个请求，下一个就补上。看顶部的 `Queued` 从 9 降到 0，期间 `Active` 始终保持在 `3/3`。开头以三分之一速度播放。

![Rex 中的 GitHub 请求队列从 9 降到 0，同时最多执行 3 个请求](./assets/soroi-tui-github-action.gif)

#### [Docker 容器管理器](./examples/tui/lazydocker/)

按 **↑/↓** 切换容器，观察 `QUERIES` 面板。容器列表始终保持订阅，资源统计的订阅从 `docs-preview` 切换到 `edge-proxy`。停止代理再启动，查看 `AFTER STOP` 和 `AFTER START`，只有 `containers` 和 `stats/edge-proxy` 显示 `Refreshed`。

![在 Rex 中切换容器订阅，启停代理后刷新两个关联查询](./assets/soroi-tui-lazydocker.gif)

### Web 服务器

<sub>本示例使用 Go 标准库的 net/http 构建 Web 服务器。</sub>

[商品详情服务](./examples/server/)用 `soroi.Fetch` 合并同一 SKU 的读取。`Executor` 允许两个商品同时回源，另一个排队。队列满时，新的未缓存商品请求会收到 **HTTP 503**。命中缓存或加入已有读取的请求不占用额外名额。

![商品详情请求合并、缓存命中与回源并发控制](./assets/soroi-server.gif)

#### GraphQL 商品推荐

4 件推荐商品来自 3 个品牌。Go 服务端的字段解析器收集品牌 ID，通过一次 `Batcher.LoadMany` 批量查询品牌目录，再按商品顺序返回品牌名称。

![4 张商品卡片只需查询一次品牌目录](./assets/soroi-server-graphql.gif)

#### Next.js 16.5

<sub>本示例使用 Next.js 16.5.1 和 TypeScript 构建页面，使用 Go 编写路由。</sub>

在[音频波形编辑器](./examples/next/)里选中第 4 到第 8 秒，放大波形、循环试听，再导出 WAV 片段。Go 路由**只扫描一次整条音轨**。全曲概览和局部波形通过 `soroi.Fetch` 共享同一份峰值索引，缩放时也能复用。

![选取并循环试听 4 秒音频，多次缩放后整曲扫描次数仍为 1](./assets/soroi-next.gif)

[观看有声录屏](./assets/soroi-next.mp4)

### 本地 Go 服务

<sub>Wails v3.1.0 让两个 React 19 窗口共用桌面应用进程内的 Go 服务。</sub>

在 [Git 客户端](./examples/wails/)左侧暂存 `shortcuts.ts`，右侧立即显示 **2 staged**，提交历史保持不变。点击 **Commit staged (2)** 后，左侧工作区清空，右侧历史顶部出现新提交。两个窗口显示相同的 HEAD。

![两个 Git 窗口共享仓库状态，提交后工作区和历史记录同步更新](./assets/soroi-wails.gif)

### MCP

<sub>本示例使用 MCP Go SDK v1.9.0 构建服务端和客户端。</sub>

**[PR 审查助手](./examples/mcp/)**

PR #42 为什么不能合并？助手发现集成测试连接数据库超时。数据库恢复后，审查者让助手重跑失败的检查，并在完成后告知能否合并。

#### MCP 服务端

状态面板和两个诊断工具共用同一份报告，排查期间只需**读取一次 CI 报告**。CI 接受重跑请求后，服务端立即使旧报告失效，面板随即显示 `RUNNING`。

```mermaid
flowchart LR
    readiness[get_merge_readiness] --> fetch["soroi.Fetch"]
    failures[get_failed_checks] --> fetch
    fetch -->|加载报告| ci["CI API"]
    rerun[rerun_failed_checks] --> ci
    ci -->|已接受重跑请求| invalidate["soroi.Client.Invalidate"]
```

#### MCP 客户端

重跑结束时，面板和跟踪任务只需**读取一次 MCP 资源**。助手再核对审批结果和合并冲突，给出能否合并的结论。

```mermaid
flowchart TD
    updated["notifications/resources/updated"] --> invalidate["cache.Invalidate(uri)"]
    invalidate --> read["resources/read × 1"]
    read --> panel["状态面板"]
    read --> task["跟踪任务"]
    task -->|PASSED| readiness[get_merge_readiness]
    task -->|FAILED| failures[get_failed_checks]
```

### Redis

<sub>本示例使用 go-redis v9.23.0 连接 Redis，实现跨客户端缓存共享。</sub>

soroi 默认把结果缓存在进程内存中。双客户端示例通过可选的 Redis 适配器让两个客户端共享同一份用户资料。

```text
source: loading user 7
A first: Alice, shared hits: 0
B first: Alice, shared hits: 1
A again: Alice, shared hits: 1
```

A 首次读取时访问数据源，B 首次读取时命中 Redis，A 再次读取时命中本地内存。

## 参与贡献

欢迎报告问题、提交补丁、改进文档或优化性能。报告问题时，请附上最小复现示例和预期行为。提交性能优化时，请提供相同负载下[优化前后的基准测试结果](./benchmarks/cache_matrix/)。

[贡献指南](./CONTRIBUTING.md)介绍了如何配置开发环境、运行测试和提交拉取请求。参与社区讨论时，请遵守[行为准则](./CODE_OF_CONDUCT.md)。如需私下报告安全漏洞，请参阅[安全报告指引](./SECURITY.md)。

## 许可证

Soroi 采用 [MIT 许可证](./LICENSE)。你可以使用、修改和分发 Soroi，包括用于商业项目。请在软件的所有副本或实质性部分中保留版权声明和许可声明。
