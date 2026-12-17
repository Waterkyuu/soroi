# Terminal dashboards

Run either Bubble Tea dashboard from this directory with Go 1.26 or later and a UTF-8 terminal of at least 80 columns by 24 rows. The drawings use Unicode block characters. Press **q** to quit.

## GitHub Actions

```sh
go run ./github_action
```

The default watchlist contains six Go and six Rust repositories. A 96 × 34 terminal shows all twelve rows. Supply one or more `owner/repo` arguments to replace it. The monitor only reads from GitHub. For automatic polling with an authenticated GitHub CLI session, run the following command.

```sh
GH_TOKEN="$(gh auth token)" go run ./github_action -interval 30s Waterkyuu/soroi cli/cli
```

The executor admits three GitHub reads at a time. At cold start, **Active 3/3** and **Queued 9** show the first three reads in progress and the other nine waiting for a slot. The counters come from `Executor.Stats()` and include job requests. The opening of the Rex recording plays at one-third speed.

Use **↑/↓** to select a repository and **Enter** to inspect the latest push run. Scroll through the jobs, then press **Esc** to close the subscription. Reopen the same attempt within 30 seconds and compare the load and cache hit counters. Press **r** to refresh the current row or open job list.

![Watching the queue drain and reopening a workflow in Rex](../../assets/soroi-tui-github-action.gif)

## Docker

```sh
docker context show
docker ps -a
go run ./lazydocker
```

The Docker CLI must be on your PATH and connected to a running engine. The dashboard uses the active Docker context, which may point to a remote host. Use **↑/↓** to select a container and **f** to refresh. In `QUERIES`, the `containers` row stays subscribed. Moving from `docs-preview` to `edge-proxy` closes the old stats subscription and starts polling `stats/edge-proxy`.

**s** starts a container, **x** stops it and **r** restarts it. These commands change real containers. Verify the name and ID before pressing **y**. Press **Esc** to cancel. If the command succeeds but the refresh fails, use **f** to retry the reads.

Watch `AFTER STOP` and `AFTER START` in the Rex recording. Only `containers` and `stats/edge-proxy` show `Refreshed`. Later polls update `LIVE STATE` without replacing the results of the last command.

![Switching stats subscriptions and refreshing the proxy and list in Rex](../../assets/soroi-tui-lazydocker.gif)

Both recordings capture live Rex terminal output. See the [English guide](../../docs/tui.en-US.md) or [Chinese guide](../../docs/tui.zh-CN.md) for query lifetimes, polling and error handling.

## Tests

```sh
go test -race ./...
```

The tests use a local HTTP server and an injected Docker command. They need neither credentials nor a running daemon.
