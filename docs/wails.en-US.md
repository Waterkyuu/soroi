# Local Go Server

[简体中文](wails.zh-CN.md)

The [Git client](../examples/wails/) connects two React 19 windows to one Go service inside a Wails v3 process. Staging updates the file counts in both windows. A commit also refreshes the history window, which shows the new commit without a manual reload.

## Installation

Install Git 2.28 or later, Go 1.26 or later, Node.js 24, pnpm 11 and the Wails v3 native build dependencies. Run from the repository root.

```sh
pnpm --dir examples/wails/frontend install --frozen-lockfile
pnpm --dir examples/wails/frontend start
```

The start command type-checks and builds the frontend, then runs the Go application with the bundle embedded. The service needs no HTTP listener. The [sample](../examples/wails/sample.go) initializes a temporary Git repository named `soundboard` with four commits and two edits.

## Complete example

1. Click **Open history**. The workspace shows the staged patch for `player.ts`. History shows **1 unstaged** and **1 staged**.
2. Click **Stage** next to `shortcuts.ts`. The patch now includes both files. The history window shows **0 unstaged** and **2 staged**. Its top commit is still `Add playback settings`.
3. Enter `Enable track crossfade`, then click **Commit staged (2)**. The workspace shows **Working tree clean**. History shows the new commit at the top. Compare the short HEAD hashes in the two headers.

![Two Wails windows update after staging and committing](../assets/soroi-wails.gif)

The [recording](../assets/soroi-wails.mp4) pairs snapshots of both running webviews. Commit IDs vary between runs. The footer shows only successful post-write refreshes reported by soroi.

| Action | Status | Staged diff | History |
| --- | --- | --- | --- |
| Stage or unstage | Refreshed | Refreshed | Unchanged |
| Commit with both windows open | Refreshed | Refreshed | Refreshed |

## Usage

### Subscribe by working tree

In [repository.go](../examples/wails/repository.go), `backend.watch` creates a `soroi.Definition[status]` named `shared` for `git status`. The workspace's second definition reads `git diff --cached` as a string. History uses a slice of revisions from `git log` instead. Each query key starts with the working tree path.

```go
return soroi.QueriesWithCombine(b.client, combineGit, shared, detail)
```

Each call subscribes to two queries and starts any required reads. `combineGit` projects the latest pair into a `snapshot`, retaining prior data on errors. [Git.Watch](../examples/wails/service.go) sends updates to the calling window. Closing a window closes its group. The other window keeps its status subscription.

### Refresh after a successful write

The shared `soroi.Mutation` handle accepts one write at a time. Before committing, the service checks the branch, HEAD and staged diff against the reviewed version. The success callback in `backend.sync` selects related keys.

```go
keys := []any{op.repo + "/status", op.repo + "/index"}
if op.verb == "commit" {
    keys = append(keys, op.repo + "/history")
}
results, err := b.client.InvalidateAndWait(ctx, keys)
```

`InvalidateAndWait` refreshes active subscriptions and returns per-key outcomes and an aggregate error. An unobserved history is invalidated without running `git log`. The footer uses `RefreshResult.Refreshed`. Each window receives its data from its own subscription. The queries can finish at different times.

## Behavior and limitations

- Use the folder button to open a trusted working tree with at least one commit. Stage, unstage and commit change that repository using local Git settings and hooks. There is no push operation. Normal exit removes only the sample.
- Results stay fresh for one minute. Use the refresh button after external changes. The application does not watch the filesystem or lock out external Git processes.
- Resolve conflicts outside the application. If Git succeeds but `MutationResult.SyncErr` reports a read failure, refresh the views without repeating the write.
- History shows the latest 30 commits. Each Git invocation has a 30-second timeout and a 2 MiB output limit. The UI shows the staged patch. Review unstaged changes in your editor before staging them.

## Complete examples and related guides

- [Desktop client](../examples/wails/) and [local Git tests](../examples/wails/repository_test.go)
- [Combining queries](queries.en-US.md) and [mutations](mutations.en-US.md)
