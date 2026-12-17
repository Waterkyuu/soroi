# Monitor GitHub Actions and manage Docker containers in a terminal

[简体中文](tui.zh-CN.md)

The GitHub Actions dashboard follows the latest push workflow in each repository. The Docker dashboard shows the current container list and live measurements for one container. Both use Bubble Tea and a separate soroi client per process.

## Complete examples

Use Go 1.26 or later and a UTF-8 terminal of at least 80 columns by 24 rows. Run each command from the repository root. Press **q** to quit.

### Inspect a GitHub Actions run

```sh
go -C examples/tui run ./github_action
```

The [monitor](../examples/tui/github_action/) requests five public repositories from the [GitHub REST API](https://docs.github.com/en/rest/actions/workflow-runs). To change the list, append space-separated names such as `Waterkyuu/soroi cli/cli`. The query selects the latest workflow with event `push` across branches. Other events, including pull requests, are excluded.

Select a repository with **↑/↓**. Press **Enter** to load up to 100 jobs and use **↑/↓** to scroll. Press **Esc** and reopen the same attempt while it is fresh. In the Rex recording, the first visit raises the load count from 5 to 6. The second visit adds one cache hit and leaves the load count at 6. The later increase comes from polling the five repositories.

![Opening a workflow twice and watching the query counters in Rex](../assets/soroi-tui-github-action.gif)

### Change a Docker container's state

```sh
docker context show
docker ps -a
go -C examples/tui run ./lazydocker
```

The [container manager](../examples/tui/lazydocker/) requires the Docker CLI and a reachable engine. Check the active Docker context before making changes. It may target a remote host. An empty engine shows an empty list.

Select a disposable container with **↑/↓**. Press **x** to stop, **s** to start or **r** to restart. Verify the displayed name and ID, then press **y** to execute or **Esc** to cancel. The Rex recording stops and starts a test proxy. The running count changes from 4 to 3 and back to 4.

![Confirming a stop and a start and observing refreshed Docker state](../assets/soroi-tui-lazydocker.gif)

## Usage

### Subscribe to repository runs

In [newMonitor](../examples/tui/github_action/main.go), each repository contributes one `soroi.Definition[run]` to the query group. The fetcher runs on demand. The shared executor admits up to three concurrent API reads and queues the rest within its configured capacity.

```go
specs = append(specs, soroi.Definition[run]{
    Key:     repo,
    Fetcher: func(ctx context.Context) (run, error) { return api.latest(ctx, repo) },
    Options: soroi.QueryOptions{RefetchInterval: interval},
})
```

`soroi.Queries(client, specs...)` publishes snapshots in repository order. Each row has its own loading and error state. A failed refresh retains any available result and marks the row stale. **r** refreshes only the selected repository or the open job list.

### Scope job polling to the expanded workflow

The monitor keys jobs by repository, run ID and attempt. In `expand`, the selected `current` run supplies the ID for the [jobs endpoint](https://docs.github.com/en/rest/actions/workflow-jobs).

```go
m.jobs = soroi.Query(m.client, key, func(ctx context.Context) ([]job, error) {
    return m.api.jobs(ctx, repo, current.ID)
}, soroi.QueryOptions{RefetchInterval: m.interval})
```

Closing the handle stops future polling for that detail view. It does not cancel an already running shared request. Results stay fresh for 30 seconds. A new run or attempt replaces the open subscription. The top counters come from `client.Stats()`.

### Refresh the container list and measurements after a write

In [newManager](../examples/tui/lazydocker/main.go), `run` executes the Docker CLI and `action` holds a confirmed operation and the full container ID. The mutation runs only after confirmation. Its success callback waits for both related queries.

```go
m.write = soroi.Mutation(client, func(ctx context.Context, a action) (action, error) {
    _, err := run(ctx, a.verb, a.target.ID)
    return a, err
}, func(ctx context.Context, a action, _ action) error {
    _, err := client.InvalidateAndWait(ctx, []any{"containers", "stats/" + a.target.ID})
    return err
})
```

The list and selected container poll every five seconds. Changing selection closes the previous stats subscription. If the observed identity or state changes before confirmation, the application rejects the pending action. If the write succeeds but synchronization fails, `MutationResult.SyncErr` reports the read failure. Press **f** to refresh without repeating the write.

## Configuration and limitations

- Without a token the monitor defaults to manual refresh. With `GH_TOKEN` or `GITHUB_TOKEN` it polls every 30 seconds. `GH_TOKEN` takes precedence. Private repositories require Actions read access.
- Set `-interval 0` to disable polling. The recording uses `-interval 12s` with authentication. Short intervals and long watchlists consume more API requests. HTTP errors appear on the affected row.
- Both commands close their handles and clients on exit. The [tests](../examples/tui/) use local doubles and run with `go -C examples/tui test -race ./...`.
