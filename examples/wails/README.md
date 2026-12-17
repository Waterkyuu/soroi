# Local Go Server

Soroi Git opens a working tree and its commit history in separate Wails windows. Both windows subscribe to the same Git status. Stage a file and the counts change in both windows. Commit it and the new HEAD appears in both without a manual refresh.

![Staging a shortcut and committing both files updates Changes and History](../../assets/soroi-wails.gif)

[Watch the recording](../../assets/soroi-wails.mp4) · [English guide](../../docs/wails.en-US.md) · [简体中文](../../docs/wails.zh-CN.md)

## Run

Install Git 2.28 or later, Go 1.26 or later, Node.js 24, pnpm 11 and the native Wails v3 build dependencies. Run from the repository root.

```sh
pnpm --dir examples/wails/frontend install --frozen-lockfile
pnpm --dir examples/wails/frontend start
```

The application creates a temporary Git repository named `soundboard` with four commits. The Go service runs inside the Wails process. It needs no HTTP server or remote repository.

1. Click **Open history**. The new window shows one staged and one unstaged file.
2. Click **Stage** beside `shortcuts.ts`. The right window shows two staged files. The log stays unchanged.
3. Review **Staged diff**, enter `Enable track crossfade` and click **Commit staged (2)**. The left window shows a clean tree. The right window shows the new commit at the top. Both show the same short hash.

The footer lists the queries that actually refreshed after the last write. **Unstage** keeps the working copy intact. Use the folder button to open a trusted local repository with an existing commit. Actions there modify its real index and history. Only the sample is removed on normal exit. Use the refresh button after external edits.

## Implementation and tests

- [Git commands](git.go) read the working tree, index and recent history.
- [Query groups and mutations](repository.go) share status by repository path and refresh history only after a commit.
- [Window service](service.go) forwards snapshots to each React view and closes subscriptions with their windows.

Build the embedded frontend before testing. The [tests](repository_test.go) run Git in temporary directories.

```sh
pnpm --dir examples/wails/frontend build
go -C examples/wails test -race ./...
```
