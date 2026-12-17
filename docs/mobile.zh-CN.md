# 查询和收藏去镰仓的车次

[English](mobile.en-US.md)

乘客在 Kumo Rail 里比较从藤泽到镰仓的几班江之电。点开一班车查看沿途停靠站，收藏后返回，就能从刚才的位置继续看，无需重新加载时刻表。

## 运行预览

[移动端示例](../examples/mobile/)使用独立的 Go 模块和 Fyne v2.8.3。在 macOS 上安装 Go 1.22 或更高版本，并按 [Fyne 开发环境说明](https://docs.fyne.io/started/quick/)完成配置。在仓库根目录运行以下命令。

```sh
go -C examples/mobile run -tags mobile .
```

时刻表和收藏服务均在本地模拟。车次时间仅用于演示，重启应用后收藏会清空。

| 操作 | 预期结果 | 时刻表累计请求次数 |
| --- | --- | ---: |
| 打开 **Departures** | 显示 08:00 至 08:48 的五班车。 | 1 |
| 滑到列表底部 | 自动加载接下来的五班车，第一班是 09:00。 | 2 |
| 点开 **09:00**，点击 **Save train** | 按钮立即显示 **Saved · Syncing…**，表示正在同步收藏。 | 2 |
| 点击 **Back** | 列表停在原来的位置，09:00 旁边的星标已变蓝。 | 2 |
| 切到 **Saved (1)**，再切回 **Departures** | 收藏页只显示 09:00，切回全部车次后仍在原来的位置。 | 2 |

<img src="../assets/soroi-mobile.gif" width="320" alt="Fyne 手机预览中，滑动加载更多车次，收藏 09:00 的列车并查看收藏列表" />

录屏来自 macOS 上的 Fyne 手机预览。表中只统计时刻表查询，收藏操作会单独发起一次写入请求。

## 分页与收藏

[行程逻辑](../examples/mobile/journey.go)在列表页和详情页之间保留同一个 `soroi.InfiniteQuery` 订阅。滑到列表底部附近时，`FetchNextPage` 根据下一页的游标加载后续车次。示例共三页。加载下一页失败时，已加载的车次仍然可见，点击 **Retry** 可以重试。

[界面](../examples/mobile/screen.go)记录滚动位置，直接从已加载的车次中筛选收藏。点击收藏时，界面先显示新的收藏状态，同时通过 `soroi.Mutation` 提交更改。写入成功后，回调用 `soroi.Set` 缓存确认结果。写入失败时，界面撤销临时更改，通过 `soroi.Get` 读取之前的状态并显示错误提示。

## 验证示例

以下命令可在不打开窗口的情况下运行交互测试，包括收藏失败时的回退测试。

```sh
go -C examples/mobile test -race -tags ci ./...
```
