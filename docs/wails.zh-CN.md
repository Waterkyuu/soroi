# 本地 Go 服务

[English](wails.en-US.md)

[Git 客户端](../examples/wails/)通过 Wails v3 让两个 React 19 窗口共用进程内的 Go 服务。暂存文件时，两个窗口同步更新文件数量。提交后，历史窗口还会自动显示新提交，无需手动刷新。

## 安装

准备 Git 2.28 或更高版本、Go 1.26 或更高版本、Node.js 24、pnpm 11 和 Wails v3 所需的原生构建依赖。在仓库根目录执行以下命令。

```sh
pnpm --dir examples/wails/frontend install --frozen-lockfile
pnpm --dir examples/wails/frontend start
```

启动命令检查前端类型、构建资源，再运行内嵌这些资源的 Go 应用。无需单独启动 HTTP 服务。[示例](../examples/wails/sample.go)会初始化名为 `soundboard` 的临时 Git 仓库，包含四次提交和两处改动。

## 完整示例

1. 点击 **Open history**。工作区显示 `player.ts` 已暂存的改动。历史窗口显示 **1 unstaged** 和 **1 staged**。
2. 点击 `shortcuts.ts` 旁的 **Stage**。暂存区的差异现在包含两个文件。历史窗口变为 **0 unstaged** 和 **2 staged**，顶部的提交仍然是 `Add playback settings`。
3. 输入 `Enable track crossfade`，点击 **Commit staged (2)**。工作区显示 **Working tree clean**，历史窗口顶部出现新提交。对比两个窗口顶部的 HEAD 短哈希，它们指向同一次提交。

![在 Wails 中暂存并提交，两个窗口同步显示新状态](../assets/soroi-wails.gif)

[录屏](../assets/soroi-wails.mp4)并排展示运行中两个 WebView 的快照。每次启动生成的提交 ID 可能不同。窗口底部只列出 soroi 确认刷新成功的查询。

| 操作 | 仓库状态 | 暂存区差异 | 提交历史 |
| --- | --- | --- | --- |
| 暂存或取消暂存 | 刷新 | 刷新 | 保持不变 |
| 两个窗口都打开时提交 | 刷新 | 刷新 | 刷新 |

## 使用方式

### 按工作树订阅

[repository.go](../examples/wails/repository.go) 中的 `backend.watch` 用 `soroi.Definition[status]` 定义共享查询 `shared`，读取 `git status`。工作区的第二个查询读取 `git diff --cached`，返回字符串。历史窗口的第二个查询读取 `git log`，返回提交记录切片。各查询键都以工作树路径开头。

```go
return soroi.QueriesWithCombine(b.client, combineGit, shared, detail)
```

每次调用都会订阅两项查询，并按需发起读取。`combineGit` 把两项查询的最新状态组合成 `snapshot`，读取失败时保留已有数据。[Git.Watch](../examples/wails/service.go) 将更新发给调用窗口。关闭窗口时会释放该窗口的查询组，另一窗口仍然订阅仓库状态。

### 写入成功后刷新

共享的 `soroi.Mutation` 句柄一次只接受一个写入操作。提交前，服务会核对分支、HEAD 和暂存区差异是否与已查看的版本一致。写入成功后，`backend.sync` 回调选择关联查询。

```go
keys := []any{op.repo + "/status", op.repo + "/index"}
if op.verb == "commit" {
    keys = append(keys, op.repo + "/history")
}
results, err := b.client.InvalidateAndWait(ctx, keys)
```

`InvalidateAndWait` 刷新有活跃订阅的查询，返回各查询的刷新结果和汇总错误。如果没有窗口订阅历史，历史缓存会失效，但不会执行 `git log`。底部的刷新标记来自 `RefreshResult.Refreshed`。两个窗口分别从自己的订阅接收数据，各项查询可能在不同时间完成。

## 行为与限制

- 点击文件夹按钮可打开可信且已有提交的本地工作树。暂存、取消暂存和提交会按该仓库的 Git 配置和钩子执行真实操作。应用不提供推送功能，正常退出时只删除临时示例仓库。
- 查询结果的新鲜期为一分钟。在外部修改文件后，请点击刷新按钮。应用不监听文件系统，也不阻止其他 Git 进程操作仓库。
- 请在应用外解决合并冲突。若 Git 操作已成功，但 `MutationResult.SyncErr` 报告读取失败，只需刷新视图，避免重复写入。
- 历史窗口显示最近 30 次提交。单次 Git 调用限时 30 秒，输出上限为 2 MiB。界面展示已暂存的差异，暂存前可在编辑器中检查未暂存的改动。

## 完整示例与相关文档

- [桌面客户端](../examples/wails/)和[本地 Git 测试](../examples/wails/repository_test.go)
- [组合查询](queries.zh-CN.md)和[写操作](mutations.zh-CN.md)
