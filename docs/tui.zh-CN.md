# 在终端监控 GitHub Actions 和管理 Docker 容器

[English](tui.en-US.md)

GitHub Actions 监控台展示各仓库最近一次推送触发的工作流。Docker 管理器展示容器列表和当前选中容器的资源用量。两个示例均使用 Bubble Tea，每个进程独立管理一个 soroi 客户端。

## 完整示例

使用 Go 1.26 或更高版本，以及至少 80 列、24 行的 UTF-8 终端。在仓库根目录分别执行以下命令，按 **q** 退出。

### 查看 GitHub Actions 任务

```sh
go -C examples/tui run ./github_action
```

[监控台](../examples/tui/github_action/)默认通过 [GitHub REST API](https://docs.github.com/en/rest/actions/workflow-runs) 读取 6 个 Go 和 6 个 Rust 公开仓库。可在命令末尾追加以空格分隔的仓库名称，例如 `Waterkyuu/soroi cli/cli`。每个仓库只取所有分支中最近一次由 `push` 触发的工作流运行记录，不包含拉取请求等其他事件。

使用 96 列、34 行的终端可同时看到全部 12 行。Rex 录屏开头以三分之一速度播放。`Active` 和 `Queued` 直接取自 `Executor.Stats()`。启动时有 3 个请求正在执行，9 个排队。每完成一个请求，队列中的下一个请求就接替它。`Queued` 从 9 降至 0 的过程中，`Active` 一直是 `3/3`，随后剩余请求陆续完成。

按 **↑/↓** 选择仓库，按 **Enter** 加载最多 100 个任务。用 **↑/↓** 滚动查看，按 **Esc** 返回，在数据仍然新鲜时重新打开同一次运行。录屏中第一次打开时累计加载次数从 12 增加到 13。第二次打开时缓存命中增加 1 次，加载次数不变。随后 12 个仓库的后台轮询也受同一并发上限约束。

![Rex 中的 GitHub 请求队列逐步清空，随后打开选中工作流的任务列表](../assets/soroi-tui-github-action.gif)

### 更改 Docker 容器状态

```sh
docker context show
docker ps -a
go -C examples/tui run ./lazydocker
```

[容器管理器](../examples/tui/lazydocker/)需要 Docker CLI 和可访问的 Docker 引擎。执行操作前请检查当前 Docker 上下文，它可能指向远程主机。引擎中没有容器时，界面显示空列表。

按 **↑/↓** 选择测试容器，观察 `QUERIES` 面板的 `SUBSCRIPTION` 列。Rex 录屏中，从 `docs-preview` 切到 `edge-proxy` 时，`stats/docs-preview` 变为 `Unsubscribed`，`stats/edge-proxy` 变为 `Subscribed`。容器列表 `containers` 始终保持订阅。

按 **x** 停止、**s** 启动或 **r** 重启。核对名称和 ID 后按 **y** 执行，或按 **Esc** 取消。录屏中，运行中的容器从 4 个减少到 3 个，再恢复到 4 个。查看 `AFTER STOP` 和 `AFTER START` 列，只有 `containers` 和 `stats/edge-proxy` 显示 `Refreshed`。横线表示该查询不在本次操作的刷新范围内。

![在 Rex 中切换容器统计订阅，停止和启动代理后分别刷新两项查询](../assets/soroi-tui-lazydocker.gif)

## 使用方式

### 订阅各仓库的工作流

[newMonitor](../examples/tui/github_action/main.go) 为每个仓库创建一个 `soroi.Definition[run]` 并加入查询组。加载函数按需执行。共享执行器最多允许三个 API 读取同时执行，其余请求在队列容量内等待。

```go
specs = append(specs, soroi.Definition[run]{
    Key:     repo.name,
    Fetcher: func(ctx context.Context) (run, error) { return api.latest(ctx, repo.name) },
    Options: soroi.QueryOptions{RefetchInterval: interval},
})
```

`soroi.Queries(client, specs...)` 按仓库顺序发布快照。每行都有独立的加载和错误状态。刷新失败时，已有结果仍然可见，该行会标记为过期。按 **r** 只刷新选中的仓库或当前打开的任务列表。

### 仅轮询展开的任务列表

任务查询键由仓库名称、运行 ID 和重跑次数组成。`expand` 使用选中记录 `current` 的 ID 访问[任务接口](https://docs.github.com/en/rest/actions/workflow-jobs)。

```go
m.jobs = soroi.Query(m.client, key, func(ctx context.Context) ([]job, error) {
    return m.api.jobs(ctx, repo, current.ID)
}, soroi.QueryOptions{RefetchInterval: m.interval})
```

关闭句柄后，详情页停止后续轮询。已经执行的共享请求仍可完成。结果的新鲜期为 30 秒。出现新的运行记录或重跑时，监控台会切换到对应的订阅。累计加载次数和缓存命中次数来自 `client.Stats()`。

### 写入后刷新容器列表和资源用量

[newManager](../examples/tui/lazydocker/main.go) 中的 `run` 执行 Docker CLI 命令，`action` 记录确认的操作和容器完整 ID。用户确认后才会执行写入。成功回调等待两个关联查询刷新。

```go
m.write = soroi.Mutation(client, func(ctx context.Context, a action) (*refreshReport, error) {
    if _, err := run(ctx, a.verb, a.target.ID); err != nil {
        return nil, err
    }
    return &refreshReport{verb: a.verb}, nil
}, func(ctx context.Context, report *refreshReport, a action) error {
    // Collect both receipts before the successful mutation snapshot is published.
    results, err := client.InvalidateAndWait(ctx, []any{"containers", "stats/" + a.target.ID})
    report.results = results
    return err
})
```

容器列表和选中容器的资源用量每五秒轮询一次。切换容器会关闭原来的统计查询句柄，停止后续轮询。[查询面板](../examples/tui/lazydocker/queries.go)显示容器名称，按完整 ID 匹配刷新结果。`LIVE STATE` 显示当前查询快照的状态。最后一列读取 `refreshReport` 中每个查询的 `soroi.RefreshResult`，分别显示 `Refreshed`、`Failed` 或 `Skipped`。后续轮询和手动刷新都会保留这些结果。

如果确认前观察到容器身份或状态变化，管理器会拒绝待执行的操作。若写入成功后同步失败，`MutationResult.SyncErr` 会报告读取错误。按 **f** 可单独重试刷新，避免重复执行写入。

## 配置与限制

- 未设置令牌时，监控台默认手动刷新。设置 `GH_TOKEN` 或 `GITHUB_TOKEN` 后默认每 30 秒轮询一次，优先使用 `GH_TOKEN`。读取私有仓库需要 Actions 读取权限。
- 使用 `-interval 0` 可关闭轮询。录屏使用已认证的请求和 `-interval 12s`。轮询间隔越短、仓库越多，消耗的 API 请求额度越多。HTTP 错误显示在对应的仓库行。
- 两个命令退出时都会关闭句柄和客户端。[测试](../examples/tui/)使用本地替身，执行命令为 `go -C examples/tui test -race ./...`。
