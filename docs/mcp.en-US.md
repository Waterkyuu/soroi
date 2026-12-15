# Diagnose and rerun a failed PR check over MCP

[简体中文](mcp.zh-CN.md)

PR #42 has approval, but a required integration check cannot connect to the test database. The reviewer wants to know what blocked the merge, then asks for a rerun after the database recovers. The assistant must stop reporting the old failure as soon as CI accepts the request and check merge readiness again when the job finishes.

## Complete example

Run the [complete Go example](../examples/mcp/) from the repository root with Go 1.25 or later. Its separate module uses the official MCP Go SDK v1.9.0 and the local soroi checkout. After Go downloads the dependencies, the replay runs offline without credentials, an LLM or a listening port.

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

The [replay](../examples/mcp/main.go) scripts the dialogue and simulates CI. It connects one MCP client session and server through `mcp.NewInMemoryTransports()`. No PR is modified. Each run starts with empty caches.

| State | What the server reads | What the client reads |
| --- | --- | --- |
| `FAILED` | The panel's resource request and both diagnostic tools share one CI report. | The panel reads the initial status once. |
| `RUNNING` | After the rerun starts, the server loads the new report once. | The panel refreshes once. The follow-up task joins the same query. |
| `PASSED` | The refreshed resource and final readiness check share one new report. | One refresh delivers the result to the panel and the task. |

The three CI reads count report loads only. The rerun is a separate write. The three MCP reads count `resources/read` requests, excluding tool calls and notifications.

## Usage

These excerpts use the types and sessions in the example. The client and server each own a separate `soroi.Client` with `StaleTime: time.Minute`. A fresh result can serve later reads for one minute unless invalidated earlier. The replay closes its query handles, sessions and caches on return.

### Diagnose the blocker with one report

In [server.go](../examples/mcp/server.go), `ci.fetch` looks up the pipeline by PR number. `soroi.Fetch` infers the immutable `report` type from the loader. It returns the report or an error. Only the loader reads the simulated CI source.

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

`get_merge_readiness` combines the check status with review approval and merge conflicts. `get_failed_checks` returns the failing job and its diagnostic summary. Both tools and the status resource use the same PR key.

### Subscribe the panel before the first read

In `replay`, the connected session waits for subscription acknowledgment before opening the panel. Closing the session releases the subscription.

```go
uri := checksURI(42)
if err := session.Subscribe(ctx, &mcp.SubscribeParams{URI: uri}); err != nil {
	return fmt.Errorf("subscribe to PR #42: %w", err)
}
panel := watch(cache, session, uri)
defer panel.Close()
```

### Share the status with a follow-up task

In [client.go](../examples/mcp/client.go), `watch` returns a separate `*soroi.QueryHandle[string]` for each consumer. The URI identifies the shared result in this session. The background loader performs MCP I/O and `readStatus` validates the URI and nonempty text before publishing the status.

```go
return soroi.Query(cache, uri, func(ctx context.Context) (string, error) {
	result, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
	if err != nil {
		return "", fmt.Errorf("read %s: %w", uri, err)
	}
	return readStatus(uri, result.Contents)
})
```

Once the panel shows `RUNNING`, the follow-up task opens a second handle for the same URI. On success, `reviewAfterChecks` asks for merge readiness again. On failure, it requests diagnostic details.

### Invalidate after CI accepts the rerun

`rerun_failed_checks` writes directly to the simulated CI source. It rejects unknown PRs and jobs that are no longer failed. After changing the status to `RUNNING`, it calls `ci.notify`. The simulated completion webhook calls the same method after storing `PASSED`.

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

The server expires the old report before sending `notifications/resources/updated`. This prevents the next resource read in the replay from returning the previous report during its freshness window.

### Refresh the matching URI

The `ResourceUpdatedHandler` in `newReviewer` invalidates the client's URI key. Active handles share a background read. If a load is already running, `RefetchAfterLoad` requests a bounded follow-up. An invalidation error cancels the replay with its cause.

```go
ResourceUpdatedHandler: func(_ context.Context, req *mcp.ResourceUpdatedNotificationRequest) {
	if err := cache.Invalidate(req.Params.URI, soroi.InvalidateOptions{RefetchAfterLoad: true}); err != nil {
		cancel(fmt.Errorf("invalidate resource: %w", err))
	}
},
```

## Error handling and common problems

- If the panel stops updating, check subscription acknowledgment and compare the notification URI with the query key. The command times out after ten seconds.
- A failed read can retain previous data. `waitStatus` checks `Snapshot.Err` and waits for fresh data with `Fetching` false. Cancellation and channel closure end the wait.
- A notification failure does not roll back a successful rerun. Check the CI state before retrying a write.

## Behavior and limitations

The example uses one public repository and fixed review metadata. Authorize requests before cache access and include repository, tenant and visibility scope in keys when they affect results. Isolate client data by server and authorization context. The freshness window does not schedule polling. After reconnecting, resubscribe and refresh the affected keys.

## Complete examples and related guides

- [Replay tests](../examples/mcp/main_test.go) cover report reuse, rerun rejection, PR isolation, malformed responses and cancellation.
- [Queries](queries.en-US.md) covers handle lifetimes and updates.
- [Invalidation](invalidation.en-US.md) covers refresh policies during active loads.
