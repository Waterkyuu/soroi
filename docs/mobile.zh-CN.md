# 弱网下的火车票

[English](mobile.en-US.md)

乘客进站时遇到断网，Kumo Rail 仍能显示本次运行中已加载的车票。乘客可以出示票码，也能看出站台信息是否经过最新确认。

## 运行预览

[移动端示例](../examples/mobile/)使用独立的 Go 模块和 Fyne v2.8.3。在 macOS 上安装 Go 1.22 或更高版本，并按 [Fyne 开发环境说明](https://docs.fyne.io/started/quick/)完成配置。在仓库根目录运行以下命令。

```sh
go -C examples/mobile run -tags mobile .
```

应用使用本地预订数据，无需账号或外部服务。重启应用可重复体验以下流程。

| 操作 | 预期结果 | 累计加载次数 |
| --- | --- | ---: |
| 打开行程 | 确认从 16 号站台出发。 | 1 |
| 点击 **Show ticket** | 票码立即出现。站台刷新失败后，**Last platform** 显示上次查到的 16 号站台，离线提示提醒乘客核对车站指示牌。 | 2 |
| 点击 **Retry connection** | 票码始终可见，站台更新为 18 号。 | 3 |
| 点击 **Back to trip** | 行程页显示 18 号站台，无需再次加载。 | 3 |

<img src="../assets/soroi-mobile.gif" width="320" alt="Fyne 手机预览中，断网时票码仍可见，恢复后站台从 16 号更新为 18 号" />

录屏来自 macOS 上的 Fyne 手机预览，圆点标记三次点击的位置。

## 刷新失败时如何保留车票

[行程](../examples/mobile/journey.go)以预订编号为键，在两个页面之间共用一个 `soroi.Query` 订阅。打开车票时，应用调用 `client.Invalidate(bookingKey)`，触发后台刷新。此时 `Snapshot()` 仍包含之前加载的车票。应用监听 `Updates()`，通过 `fyne.Do` 在 Fyne 事件线程上更新界面。

[界面](../examples/mobile/screen.go)分别判断 `HasData` 和 `Err`。刷新失败时，界面保留票码，同时标明站台信息尚未重新确认。首次加载失败时没有可用票码，界面提供 **Try again** 按钮。返回行程页后，应用直接读取同一个查询的最新快照。

## 适用范围与验证

预订、断网和站台变更均由本地数据源模拟。二维码只包含 `SOROI-DEMO:K7V2H9`，不能用于乘车。客户端仅在本次运行期间将结果保存在内存中。如果需要在重启应用后出示车票，还需单独设计持久化存储和票据有效性检查。

运行以下命令可以在不打开窗口的情况下测试交互流程。

```sh
go -C examples/mobile test -race -tags ci ./...
```
