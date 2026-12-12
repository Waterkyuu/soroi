# Wails local backend

[简体中文](wails.zh-CN.md)

[Disk Inspector](../examples/wails/) displays a folder's logical size, file count, subfolder count, storage map and largest files. All five panels share one directory walk. Open a second window to see how a write refreshes both views through the same Go client.

## Installation

The example has its own Go module. Use Go 1.26+, Node.js 24, pnpm 11 and the native build prerequisites for Wails v3. Run from the repository root.

```sh
pnpm --dir examples/wails/frontend install --frozen-lockfile
pnpm --dir examples/wails/frontend start
```

The start script type-checks the React 19 frontend, builds the embedded assets and launches the desktop application. The Go backend runs in the same process. No Wails CLI or external server is required.

## Complete example

Choose **Play demo** in a fresh process with one window. Expand **soroi Inspector** to inspect events. The counters are cumulative.

| Step | Visible report | Disk scans | What changed |
| --- | --- | ---: | --- |
| Open Studio | 704 MB, 11 files, 6 folders | 1 | Five queries, four merged requests |
| Switch to Archive | 474 MB | 2 | A second folder has its own key |
| Return to Studio | 704 MB | 2 | Five cache hits |
| Add 100 MB | 804 MB, 12 files | 3 | One write triggers one refresh |
| Fail scans | 804 MB, Stale | 3 | Three retries fail before traversal |
| Restore scans | 804 MB, Ready | 4 | A successful refresh clears the error |

To test two windows, restart the application, leave Studio selected and choose **New window**. The second window adds five cache hits. Choose **Add 100 MB** once. Both windows show 804 MB and the total rises from one scan to two. Repeating the write adds another file each time.

## Usage

### Subscribe once per window

In [inspector.go](../examples/wails/inspector.go), the fetcher of a `soroi.Definition[report]` walks the folder identified by its path. The five entries share this key. The application supplies a `combine` function that projects their snapshots into one typed `view`.

```go
return soroi.QueriesWithCombine(
    b.client, combine, query, query, query, query, query,
)
```

[Disk.Watch](../examples/wails/service.go) forwards the group's updates to React. Changing folders closes the previous group. Closing a window releases its subscriptions. The application owns the client until shutdown.

### Refresh after a write

The Studio mutation runs the following success callback after creating the file. The key is the same directory path used by the subscriptions.

```go
func(ctx context.Context, _ string, folder string) error {
    _, err := client.InvalidateAndWait(ctx, folder)
    return err
}
```

A write error stops the mutation. A refresh error after a successful write appears in `SyncErr`. Choose **Rescan** to retry the read without creating another file.

## Configuration and limitations

- Each process uses a five-minute freshness window and a cache limit of 12 entries. **Queries** counts hits plus misses. **Disk scans** counts calls to the walker, including explicit refreshes. [Diagnostic events](events.en-US.md) drive the inspector.
- **Fail scans** affects every window. Only the injected error is retried, up to three times at 700 ms intervals. With no previous report, a failed read displays an error without totals.
- Studio and Archive contain temporary files created with truncation. MB represents 1,000,000 logical bytes. Physical allocation depends on the filesystem. Normal shutdown removes the samples.
- **Select folder** uses the native picker. The [scanner](../examples/wails/scan.go) reads metadata only, skips symbolic links and returns up to 100 largest files and 100 possible copies. Matching names and sizes do not establish identical contents. Use **Rescan** after external changes.

## Complete examples and related guides

- [Desktop application](../examples/wails/) and [backend tests](../examples/wails/inspector_test.go)
- [Combining queries](queries.en-US.md) and [mutations](mutations.en-US.md)
