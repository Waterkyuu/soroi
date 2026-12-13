# 用 MCP 服务端和客户端跟踪 PR 检查

[English](mcp.en-US.md)

两个模型上下文协议（MCP）工具分别查询 PR #42 的 CI 状态和失败任务。CI 通过后，客户端收到一条资源通知，100 个本地订阅都能看到新状态，PR #43 无需刷新。

## 完整示例

使用 Go 1.25 或更高版本，从仓库根目录运行[完整 Go 示例](../examples/mcp/)。独立模块使用官方 MCP Go SDK v1.8.0 和本地 soroi 源码。Go 下载依赖后即可离线回放，无需凭据、大模型或监听端口。

```sh
cd examples/mcp
go run .
```

```text
soroi  /  PR MISSION CONTROL                       LOCAL MCP
------------------------------------------------------------
SERVER  PR #42   40 calls across 2 tools   1 CI read
CHECKS  PR #42   FAILED   lint, unit
CLIENT  PR #42   100 watchers   1 resources/read
UPDATE  PR #42   PASSED   1 refresh   100 watchers updated
OTHER   PR #43   0 refreshes
```

[回放程序](../examples/mcp/main.go)通过 `mcp.NewInMemoryTransports()` 连接一个 MCP 客户端会话和一个服务端。每次运行都会重新创建空缓存和模拟 CI 服务。

| 统计项 | 回放中的计数范围 |
| --- | --- |
| 1 CI read | 顺序调用两种工具各 20 次，服务端加载函数共执行一次。 |
| 1 resources/read | PR #42 的 100 个本地查询句柄只向服务端发出一次初始读取。PR #43 有独立的初始读取。 |
| 1 refresh | 客户端再读取一次 PR #42，100 个句柄都收到 `PASSED`。回放会逐个核对更新通道。 |

## 使用方式

以下片段使用示例中定义的类型和会话。两端分别持有独立的 `soroi.Client`，均设置 `StaleTime: time.Minute`。没有提前失效时，后续读取可在一分钟内复用新鲜结果。回放返回时会关闭句柄、会话和缓存。

### 在工具间共享 CI 报告

[server.go](../examples/mcp/server.go) 中的 `ci.fetch` 根据 PR 编号找到流水线 `run`。只读的 `report` 包含状态和失败任务名称。`Fetch` 从加载函数推断该类型，返回报告或错误。只有执行加载时才会访问模拟数据源。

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

每次调用 `get_pr_checks` 或 `get_failed_jobs` 都会执行各自的处理函数，分别从同一份报告提取不同字段。资源处理函数也复用这次查询。

### 为每个 URI 建立一次订阅

在 `replay` 中，已连接的 MCP 客户端会话先等待服务端确认订阅，再创建本地查询句柄。关闭会话时会释放两项订阅。

```go
for _, number := range []int{42, 43} {
	if err := session.Subscribe(ctx, &mcp.SubscribeParams{URI: checksURI(number)}); err != nil {
		return fmt.Errorf("subscribe to PR #%d: %w", number, err)
	}
}
```

### 在本地订阅间共享读取

[client.go](../examples/mcp/client.go) 中的 `watch` 为每个消费者返回独立的 `*soroi.QueryHandle[string]`。同一会话内以 URI 标识共享数据。后台加载函数执行 MCP 读取，`readStatus` 检查结果是否只有一条非空文本，且 URI 与请求一致。

```go
return soroi.Query(cache, uri, func(ctx context.Context) (string, error) {
	result, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
	if err != nil {
		return "", fmt.Errorf("read %s: %w", uri, err)
	}
	return readStatus(uri, result.Contents)
})
```

### 发布 CI 变更

初始读取全部完成后，`replay` 先更新数据源，再使服务端缓存失效，最后通过 `notifications/resources/updated` 发送资源 URI。按此顺序执行，可以避免下一次读取复用仍在新鲜期内的旧报告。

```go
run.current.Store(&report{status: "PASSED"})
if err := ci.cache.Invalidate(42); err != nil {
	return fmt.Errorf("expire CI report: %w", err)
}
if err := server.ResourceUpdated(ctx, &mcp.ResourceUpdatedNotificationParams{URI: checksURI(42)}); err != nil {
	return fmt.Errorf("notify watchers: %w", err)
}
```

### 刷新受影响的订阅

`newReviewer` 中的 `ResourceUpdatedHandler` 字段接收 URI。按精确键失效后，已启用的订阅会共享一次后台读取。如果正在加载，`RefetchAfterLoad` 会请求一次有界补刷。失效失败时，回放通过取消函数传递错误。

```go
ResourceUpdatedHandler: func(_ context.Context, req *mcp.ResourceUpdatedNotificationRequest) {
	if err := cache.Invalidate(req.Params.URI, soroi.InvalidateOptions{RefetchAfterLoad: true}); err != nil {
		cancel(fmt.Errorf("invalidate resource: %w", err))
	}
},
```

## 错误处理与常见问题

- 状态未变化时，检查服务端是否确认订阅，以及通知中的 URI 是否与查询键一致。命令会在十秒后超时。
- 读取失败时可能保留旧数据。`waitStatus` 检查 `Snapshot.Err`，并等待 `Fetching` 为 false 的新鲜数据。通道关闭或上下文取消都会结束等待。

## 行为与限制

服务端仅处理一个公开仓库。实际接入时应在读取缓存前对每个请求鉴权，并在结果受影响时将仓库、租户和可见范围纳入键。客户端数据应按服务端和授权上下文隔离。仅共享可安全复用的读取。重复调用写入工具可能代表独立操作。

100 个订阅位于同一应用中。其他会话不会共享该应用的本地查询。新鲜期本身不会触发定时读取。重新连接后，应用应重新订阅并刷新相关键。

## 完整示例与相关文档

- [回放测试](../examples/mcp/main_test.go)验证读取次数、隔离、无效内容和取消。
- [查询](queries.zh-CN.md)介绍句柄生命周期与状态更新。
- [失效](invalidation.zh-CN.md)介绍加载期间的刷新策略。
