# PR review assistant

PR #42 has approval but cannot merge. The integration check timed out while connecting to the test database. After the database recovers, the reviewer asks the assistant to rerun the check and report whether the PR is ready.

Run the replay from the repository root with Go 1.25 or later. The MCP Go SDK connects a client and server in memory. The review dialogue and CI service are simulated, so no credentials, model or listening port are required.

```sh
cd examples/mcp
go run .
go test -race ./...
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

## Why the report needs to change immediately

The [server](server.go) lets the status panel and both diagnostic tools reuse one CI report for up to a minute. Waiting a minute after a successful rerun request would leave the panel showing a failure. The write goes directly to CI. Once accepted, it invalidates the report for PR #42 before notifying subscribers.

```mermaid
flowchart LR
    readiness[get_merge_readiness] --> fetch["soroi.Fetch"]
    failures[get_failed_checks] --> fetch
    fetch -->|Load report| ci["CI API"]
    rerun[rerun_failed_checks] --> ci
    ci -->|Rerun accepted| invalidate["soroi.Client.Invalidate"]
```

## How the assistant follows the rerun

The [client](client.go) subscribes to the PR resource once. The panel tracks the PR throughout the review. A separate task joins when the rerun starts. When CI finishes, both handles share one resource read. The task checks merge readiness on success or retrieves failure details on failure.

```mermaid
flowchart TD
    updated["notifications/resources/updated"] --> invalidate["cache.Invalidate(uri)"]
    invalidate --> read["resources/read × 1"]
    read --> panel["Status panel"]
    read --> task["Follow-up task"]
    task -->|PASSED| readiness[get_merge_readiness]
    task -->|FAILED| failures[get_failed_checks]
```

The [replay](main.go) performs three report reads and three MCP resource reads, one per state. The [tests](main_test.go) also cover repeated calls, independent subscribers, PR isolation and rejected reruns. See the [English guide](../../docs/mcp.en-US.md) or [Chinese guide](../../docs/mcp.zh-CN.md) for the cache keys and notification order.
