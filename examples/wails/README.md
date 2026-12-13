# Disk Inspector

Five panels ask for the same folder. The first window walks the disk once. A second window reuses the report. Add a file in either window and both update after one more walk.

![Disk Inspector showing shared scans, cache hits, a write and three retries](../../assets/soroi-wails.gif)

[Watch the 24-second recording](../../assets/soroi-wails.mp4) · [English guide](../../docs/wails.en-US.md) · [简体中文](../../docs/wails.zh-CN.md)

## Run

Use Go 1.26+, Node.js 24, pnpm 11 and the system build dependencies for Wails v3. Run from the repository root.

```sh
pnpm --dir examples/wails/frontend install --frozen-lockfile
pnpm --dir examples/wails/frontend start
```

Choose **Play demo** to replay the recording. The **soroi Inspector** bar shows five queries, four merged requests and one disk scan at startup. Watch the disk scan count stay flat when returning to Studio. The report grows from 704 MB to 804 MB and remains visible through three simulated retries.

For a manual test, restart, click **New window** in Studio and select **Add 100 MB** once. Both windows should show 804 MB after two scans in total. **Fail scans** affects all windows. Select **Restore scans** to resume normal reads.

**Select folder** opens a read-only view of a local directory. The Go backend only writes to its private Studio sample. File sizes are logical lengths. The app removes both temporary sample directories on normal exit.

## Follow the data

- [scan.go](scan.go) collects metadata and builds an immutable report.
- [inspector.go](inspector.go) groups subscriptions by folder and refreshes the affected key after a mutation.
- [service.go](service.go) owns window subscriptions and forwards snapshots and diagnostic events to [React](frontend/app.tsx).

Build the webview before testing the Go module because the application embeds its assets.

```sh
pnpm --dir examples/wails/frontend build
go -C examples/wails test -race ./...
```
