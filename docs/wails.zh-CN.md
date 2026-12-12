# Wails 本地后端

[English](wails.en-US.md)

[Disk Inspector](../examples/wails/) 显示目录的逻辑大小、文件数、子目录数、空间分布和最大文件。五个面板共享一次目录遍历。打开第二个窗口，可以观察同一个 Go 客户端如何在写入后同步刷新两个窗口。

## 安装

示例使用独立的 Go 模块。准备 Go 1.26+、Node.js 24、pnpm 11 和 Wails v3 所需的系统构建依赖。在仓库根目录运行以下命令。

```sh
pnpm --dir examples/wails/frontend install --frozen-lockfile
pnpm --dir examples/wails/frontend start
```

启动脚本检查 React 19 前端类型，构建内嵌资源并启动桌面应用。Go 后端在同一进程中运行，无需 Wails CLI 或外部服务。

## 完整示例

首次启动后保留一个窗口，点击 **Play demo**。展开 **soroi Inspector** 可查看事件。表中计数为进程内累计值。

| 步骤 | 界面显示 | 磁盘扫描次数 | 变化原因 |
| --- | --- | ---: | --- |
| 打开 Studio | 704 MB，11 个文件，6 个子目录 | 1 | 五次查询，合并四次请求 |
| 切换到 Archive | 474 MB | 2 | 不同目录使用独立的查询键 |
| 返回 Studio | 704 MB | 2 | 五次缓存命中 |
| 添加 100 MB | 804 MB，12 个文件 | 3 | 写入一次，刷新一次 |
| 模拟扫描失败 | 804 MB，Stale | 3 | 三次重试均在遍历前失败 |
| 恢复扫描 | 804 MB，Ready | 4 | 刷新成功后清除错误 |

验证双窗口同步时，重新启动应用，保持选中 Studio，点击 **New window**。第二个窗口会增加五次缓存命中。点击一次 **Add 100 MB**，两个窗口都显示 804 MB，扫描总次数从一次增加到两次。每次重复写入都会再创建一个文件。

## 使用方式

### 为每个窗口建立订阅

在 [inspector.go](../examples/wails/inspector.go) 中，`soroi.Definition[report]` 的加载函数按路径遍历目录。五个订阅使用相同的键。应用提供的 `combine` 函数将各自的快照组合为一个类型为 `view` 的视图。

```go
return soroi.QueriesWithCombine(
    b.client, combine, query, query, query, query, query,
)
```

[Disk.Watch](../examples/wails/service.go) 将组合结果发给 React。切换目录时关闭上一组订阅，关闭窗口时释放该窗口的订阅。客户端由应用持有，退出时关闭。

### 写入后刷新

Studio 的写操作在文件创建成功后调用以下回调。查询键与订阅使用的目录路径相同。

```go
func(ctx context.Context, _ string, folder string) error {
    _, err := client.InvalidateAndWait(ctx, folder)
    return err
}
```

写入失败会中止操作。写入成功后若刷新失败，错误记录在 `SyncErr` 中。点击 **Rescan** 可以重新读取，避免重复创建文件。

## 配置说明与限制

- 每个进程使用五分钟的新鲜期，缓存上限为 12 个条目。**Queries** 统计缓存命中和未命中次数之和。**Disk scans** 统计实际调用目录遍历函数的次数，包括主动刷新。检查器通过[诊断事件](events.zh-CN.md)更新。
- **Fail scans** 会影响所有窗口。只有模拟错误会触发重试，最多三次，间隔 700 毫秒。首次读取失败时没有历史报告，界面显示错误，统计值留空。
- Studio 和 Archive 使用临时文件，通过设置文件长度生成样本。每 MB 表示 1,000,000 个逻辑字节，实际占用空间由文件系统决定。正常退出时会清理样本。
- **Select folder** 打开系统目录选择器。[扫描器](../examples/wails/scan.go) 仅读取元数据，跳过符号链接，最多返回 100 个最大文件和 100 个疑似副本。同名且大小相同不能证明内容相同。外部修改文件后可点击 **Rescan**。

## 完整示例与相关文档

- [桌面应用](../examples/wails/)与[后端测试](../examples/wails/inspector_test.go)
- [组合查询](queries.zh-CN.md)与[写操作](mutations.zh-CN.md)
