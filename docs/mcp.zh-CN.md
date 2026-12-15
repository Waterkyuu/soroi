# 通过 MCP 排查并重跑失败的 PR 检查

[English](mcp.en-US.md)

PR #42 已通过审批，但必需的集成测试连接数据库超时。审查者先请助手找出阻塞合并的原因，等数据库恢复后再要求重跑。CI 接受请求后，面板需要及时清除旧的失败状态。任务结束时，助手还要重新确认能否合并。

## 完整示例

使用 Go 1.25 或更高版本，从仓库根目录运行[完整 Go 示例](../examples/mcp/)。独立模块使用官方 MCP Go SDK v1.9.0 和本地 soroi 源码。Go 下载依赖后即可离线回放，无需凭据、大模型或监听端口。

```sh
cd examples/mcp
go run .
```

```text
PR #42 | Why is this pull request blocked?
Panel    FAILED
Review   Blocked by a failed required check.
Details  integration: timed out connecting to the test database

The database is back. Rerun the failed check and tell me when I can merge.
CI       Rerun accepted.
Panel    RUNNING
Panel    PASSED
Review   Approved, no conflicts, all required checks passed. Ready to merge.

CI report reads: 3 (1 during diagnosis)
MCP resource reads: 3 (1 on completion)
```

[回放程序](../examples/mcp/main.go)使用预设对话和模拟 CI 服务，通过 `mcp.NewInMemoryTransports()` 连接一个 MCP 客户端会话和一个服务端。程序不会修改真实 PR，每次运行都从空缓存开始。

| 状态 | 服务端读取 | 客户端读取 |
| --- | --- | --- |
| `FAILED` | 面板的资源请求和两个诊断工具共用一次 CI 报告读取。 | 面板读取一次初始状态。 |
| `RUNNING` | 重跑开始后，服务端加载一次新报告。 | 面板刷新一次，跟踪任务随后加入同一查询。 |
| `PASSED` | 资源刷新和最终合并条件检查共用一次新报告读取。 | 面板和跟踪任务通过一次刷新收到结果。 |

三次 CI 读取只统计报告加载，重跑是单独的写操作。三次 MCP 读取只统计 `resources/read` 请求，不包含工具调用和通知。

## 使用方式

以下片段使用示例中的类型和会话。客户端与服务端各自持有独立的 `soroi.Client`，均设置 `StaleTime: time.Minute`。没有提前失效时，后续读取可在一分钟内复用新鲜结果。回放返回时关闭查询句柄、会话和缓存。

### 用同一份报告排查阻塞原因

[server.go](../examples/mcp/server.go) 中的 `ci.fetch` 根据 PR 编号找到流水线。`soroi.Fetch` 从加载函数推断只读的 `report` 类型，返回报告或错误。只有加载函数会访问模拟 CI 数据源。

```go
return soroi.Fetch(
	ctx,
	c.cache,
	number,
	func(ctx context.Context) (report, error) {
		run.loads.Add(1)
		return *run.current.Load(), ctx.Err()
	},
)
```

`get_merge_readiness` 综合检查 CI 状态、审批结果和合并冲突。`get_failed_checks` 返回失败的任务名称和错误摘要。两个工具和状态资源都以同一个 PR 编号为键。

### 在首次读取前订阅面板资源

在 `replay` 中，已连接的会话先等待服务端确认订阅，再打开面板。关闭会话时释放订阅。

```go
uri := checksURI(42)
if err := session.Subscribe(ctx, &mcp.SubscribeParams{URI: uri}); err != nil {
	return fmt.Errorf("subscribe to PR #42: %w", err)
}
panel := watch(cache, session, uri)
defer panel.Close()
```

### 让跟踪任务与面板共享状态

[client.go](../examples/mcp/client.go) 中的 `watch` 为每个消费者返回独立的 `*soroi.QueryHandle[string]`。同一会话内以 URI 标识共享结果。后台加载函数执行 MCP 读取，`readStatus` 在发布前检查 URI 是否匹配、文本是否非空。

```go
return soroi.Query(cache, uri, func(ctx context.Context) (string, error) {
	result, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
	if err != nil {
		return "", fmt.Errorf("read %s: %w", uri, err)
	}
	return readStatus(uri, result.Contents)
})
```

面板显示 `RUNNING` 后，跟踪任务为同一 URI 打开第二个句柄。重跑通过时，`reviewAfterChecks` 会重新查询合并条件。重跑失败时，它会查询失败详情。

### 在 CI 接受重跑请求后使报告失效

`rerun_failed_checks` 直接写入模拟 CI 数据源。PR 不存在或检查已不处于失败状态时，服务端会拒绝重跑。状态改为 `RUNNING` 后，服务端调用 `ci.notify`。模拟的 CI 完成回调写入 `PASSED` 后也调用同一方法。

```go
func (c *ci) notify(ctx context.Context, number int) error {
	if err := c.cache.Invalidate(number); err != nil {
		return fmt.Errorf("expire CI report: %w", err)
	}
	if err := c.server.ResourceUpdated(
		ctx,
		&mcp.ResourceUpdatedNotificationParams{URI: checksURI(number)},
	); err != nil {
		return fmt.Errorf("notify subscribers: %w", err)
	}
	return nil
}
```

服务端先使旧报告失效，再发送 `notifications/resources/updated`。这样，回放中的下一次资源读取就不会复用仍在新鲜期内的旧报告。

### 按 URI 刷新对应的查询

`newReviewer` 中的 `ResourceUpdatedHandler` 使用通知中的 URI 使客户端查询失效。已启用的句柄共享一次后台读取。如果正在加载，`RefetchAfterLoad` 会请求一次有界补刷。失效失败时，回放会取消并传递错误原因。

```go
ResourceUpdatedHandler: func(_ context.Context, req *mcp.ResourceUpdatedNotificationRequest) {
	if err := cache.Invalidate(req.Params.URI, soroi.InvalidateOptions{RefetchAfterLoad: true}); err != nil {
		cancel(fmt.Errorf("invalidate resource: %w", err))
	}
},
```

## 错误处理与常见问题

- 面板不再更新时，检查服务端是否确认订阅，以及通知中的 URI 是否与查询键一致。命令会在十秒后超时。
- 读取失败时可能保留旧数据。`waitStatus` 检查 `Snapshot.Err`，并等待 `Fetching` 为 false 的新鲜数据。通道关闭或上下文取消都会结束等待。
- 通知失败不会撤销已成功启动的重跑。重试写操作前应先核对 CI 状态。

## 行为与限制

示例只处理一个公开仓库，审批和冲突信息在回放期间保持不变。实际接入时应在读取缓存前对每个请求鉴权，并在结果受影响时将仓库、租户和可见范围纳入键。客户端数据应按服务端和授权上下文隔离。新鲜期本身不会触发轮询。重新连接后，应用应重新订阅并刷新相关键。

## 完整示例与相关文档

- [回放测试](../examples/mcp/main_test.go)验证报告复用、重跑拒绝、PR 隔离、无效响应和取消。
- [查询](queries.zh-CN.md)介绍句柄生命周期与状态更新。
- [失效](invalidation.zh-CN.md)介绍加载期间的刷新策略。
