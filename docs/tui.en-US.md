# Monitor GitHub Actions and manage Docker containers in a terminal

[简体中文](tui.zh-CN.md)

The GitHub Actions dashboard follows the latest push workflow in each repository. The Docker dashboard shows the current container list and live measurements for one container. Both use Bubble Tea and a separate soroi client per process.

## Complete examples

Use Go 1.26 or later and a UTF-8 terminal of at least 80 columns by 24 rows. Run each command from the repository root. Press **q** to quit.

### Inspect a GitHub Actions run

```sh
go -C examples/tui run ./github_action
```

The [monitor](../examples/tui/github_action/) reads six Go and six Rust repositories from the [GitHub REST API](https://docs.github.com/en/rest/actions/workflow-runs). To change the list, append space-separated names such as `Waterkyuu/soroi cli/cli`. The query selects the latest workflow with event `push` across branches. Other events, including pull requests, are excluded.

A 96 × 34 terminal shows all twelve rows. The Rex recording opens at one-third speed. The monitor reads `Active` and `Queued` directly from `Executor.Stats()`. At startup three reads run and nine wait. As each read finishes, a waiting request takes its slot. `Active` stays at `3/3` until `Queued` reaches zero. The remaining requests then finish.

Select a repository with **↑/↓** and press **Enter** to load up to 100 jobs. Scroll with **↑/↓**, press **Esc** and reopen the same attempt while it is fresh. In the recording, the first visit raises the cumulative load count from 12 to 13. The second adds one cache hit without another load. Background polling then refreshes all twelve rows under the same limit.

![The GitHub request queue drains before the selected workflow opens in Rex](../assets/soroi-tui-github-action.gif)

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
    Key:     repo.name,
    Fetcher: func(ctx context.Context) (run, error) { return api.latest(ctx, repo.name) },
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

Closing the handle stops future polling for that detail view. It does not cancel an already running shared request. Results stay fresh for 30 seconds. A new run or attempt replaces the open subscription. Cumulative loads and cache hits come from `client.Stats()`.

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
