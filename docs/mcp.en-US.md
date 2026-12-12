# MCP server and client for PR checks

[简体中文](mcp.zh-CN.md)

Two Model Context Protocol (MCP) tools answer different questions about PR #42. One reports the CI status and the other names the failed jobs. When CI passes, a single resource notification lets 100 local watchers see the new status without refreshing PR #43.

## Complete example

Run the [complete Go example](../examples/mcp/) from the repository root with Go 1.25 or later. Its separate module uses the official MCP Go SDK v1.8.0 and the local soroi checkout. After Go downloads the dependencies, the replay runs offline without credentials, an LLM or a listening port.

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

[The replay](../examples/mcp/main.go) connects one MCP client session to one server with `mcp.NewInMemoryTransports()`. Each run starts with empty caches and a simulated CI service.

| Measurement | What the replay counts |
| --- | --- |
| 1 CI read | The server loader runs once during 20 sequential pairs of tool calls. |
| 1 resources/read | The server receives one initial read for PR #42 across 100 local query handles. PR #43 has its own initial read. |
| 1 refresh | One more MCP read for PR #42 delivers `PASSED` to all 100 handles. The replay checks each update channel. |

## Usage

The following excerpts use the types and sessions in the example. Each endpoint owns a separate `soroi.Client` with `StaleTime: time.Minute`. A fresh value can satisfy later reads for one minute unless invalidated earlier. The replay closes its handles, sessions and caches on return.

### Share the CI report across tools

In [server.go](../examples/mcp/server.go), `ci.fetch` resolves the PR number to a pipeline named `run`. The immutable `report` contains the status and failed job names. `Fetch` infers this type from the loader and returns a report or an error. Only a load reaches the simulated source.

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

Each call to `get_pr_checks` or `get_failed_jobs` still executes its handler. Each selects a different field from the same report. The resource handler also uses this lookup.

### Subscribe once per URI

In `replay`, the connected MCP client session waits for subscription acknowledgment before creating local watchers. Closing the session releases both subscriptions.

```go
for _, number := range []int{42, 43} {
	if err := session.Subscribe(ctx, &mcp.SubscribeParams{URI: checksURI(number)}); err != nil {
		return fmt.Errorf("subscribe to PR #%d: %w", number, err)
	}
}
```

### Share a read across local watchers

In [client.go](../examples/mcp/client.go), `watch` returns a new `*soroi.QueryHandle[string]` per consumer. The URI identifies shared data in this session. The background loader performs MCP I/O and `readStatus` checks for one nonempty text result with the requested URI.

```go
return soroi.Query(cache, uri, func(ctx context.Context) (string, error) {
	result, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
	if err != nil {
		return "", fmt.Errorf("read %s: %w", uri, err)
	}
	return readStatus(uri, result.Contents)
})
```

### Publish a CI change

After all initial reads finish, `replay` updates the source, expires the server entry and sends the URI in a `notifications/resources/updated` message. This order prevents the next read from reusing the previous fresh report.

```go
run.current.Store(&report{status: "PASSED"})
if err := ci.cache.Invalidate(42); err != nil {
	return fmt.Errorf("expire CI report: %w", err)
}
if err := server.ResourceUpdated(ctx, &mcp.ResourceUpdatedNotificationParams{URI: checksURI(42)}); err != nil {
	return fmt.Errorf("notify watchers: %w", err)
}
```

### Refresh the affected watchers

The `ResourceUpdatedHandler` field in `newReviewer` receives the URI. Invalidating the exact key starts a background read for its enabled watchers. `RefetchAfterLoad` requests a bounded follow-up if a load is already running. The replay's cancellation function propagates invalidation failures.

```go
ResourceUpdatedHandler: func(_ context.Context, req *mcp.ResourceUpdatedNotificationRequest) {
	if err := cache.Invalidate(req.Params.URI, soroi.InvalidateOptions{RefetchAfterLoad: true}); err != nil {
		cancel(fmt.Errorf("invalidate resource: %w", err))
	}
},
```

## Error handling and common problems

- If the status never changes, check the subscription acknowledgment and compare the notification URI with the query key. The command times out after ten seconds.
- A failed read can retain earlier data. `waitStatus` checks `Snapshot.Err` and waits for fresh data with `Fetching` false. A closed channel or cancellation ends the wait.

## Behavior and limitations

The server covers one public repository. Authorize each request before cache access and include the repository, tenant and visibility scope in keys when they affect results. Keep client data scoped to its server and authorization context. Share only safe reads. A repeated write tool call can represent a separate action.

The 100 watchers live in one application. Separate sessions do not share its local queries. A freshness window alone does not schedule periodic reads. Applications that reconnect should reestablish subscriptions and refresh affected keys.

## Complete examples and related guides

- [Replay tests](../examples/mcp/main_test.go) verify read counts, isolation, invalid content and cancellation.
- [Queries](queries.en-US.md) covers handle lifetimes and updates.
- [Invalidation](invalidation.en-US.md) covers refresh policies during active loads.
