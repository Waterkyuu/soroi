# Kumo Rail 车次查询与目的地搜索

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

<img src="../assets/soroi-mobile.gif" width="380" alt="Fyne 手机预览中，滑动加载更多车次，收藏 09:00 的列车并查看收藏列表" />

录屏来自 macOS 上的 Fyne 手机预览。表中只统计时刻表查询，收藏操作会单独发起一次写入请求。

## 分页与收藏

[行程逻辑](../examples/mobile/journey.go)在列表页和详情页之间保留同一个 `soroi.InfiniteQuery` 订阅。滑到列表底部附近时，`FetchNextPage` 根据下一页的游标加载后续车次。示例共三页。加载下一页失败时，已加载的车次仍然可见，点击 **Retry** 可以重试。

[界面](../examples/mobile/screen.go)记录滚动位置，直接从已加载的车次中筛选收藏。点击收藏时，界面先显示新的收藏状态，同时通过 `soroi.Mutation` 提交更改。写入成功后，回调用 `soroi.Set` 缓存确认结果。写入失败时，界面撤销临时更改，通过 `soroi.Get` 读取之前的状态并显示错误提示。

## 实时搜索目的地

[目的地选择器](../examples/mobile/search/)与车次示例独立运行。在仓库根目录执行以下命令。

```sh
go -C examples/mobile run -tags mobile ./search
```

输入 **Kama**，在请求发出后、结果返回前继续输入到 **Kamaku**，再趁第二次请求还在等待响应时补全 **Kamakura**。等结果出现后清空输入框，再输入一次 **Kamakura**。选中神奈川县（Kanagawa）的镰仓后，选择只在本次运行中保留，不会改变车次示例。

<img src="../assets/soroi-mobile-search.gif" width="380" alt="两次旧搜索被取消，Kamakura 返回 200 OK，再次搜索命中缓存" />

录屏下方的 **Request activity** 面板按[本次实录的事件记录](../assets/soroi-mobile-search.csv)同步回放，仅在 GIF 中显示。每条横线从调用 `http.Client.Do` 开始，横轴以首次 HTTP 请求为零点。事件记录中的时间以录屏开始为零点，单位为微秒。

- **Kama** 和 **Kamaku** 都在改词前触发了 `httptrace.WroteRequest`。改词后，两次 HTTP 调用均返回 `context canceled`，soroi 以 `ReasonCancel` 丢弃结果。这能确认客户端取消了请求，服务端仍可能处理过请求。
- **Kamakura** 返回 **200 OK**。再次搜索时，soroi 记录了 `EventCacheHit`，没有发出第四次 HTTP 请求。

防抖期间被取消的输入没有发出 HTTP 请求，因此不计入面板。实际运行时，如果网络响应快于输入，旧请求可能在改词前就已完成。

录屏来自 macOS 上的 Fyne 手机预览。推荐目的地来自本地，搜索词会发送到 [Open-Meteo 地理编码接口](https://open-meteo.com/en/docs/geocoding-api)，地点数据由 [GeoNames](https://www.geonames.org/) 提供。实时搜索需要联网，返回内容可能变化。请求失败时可点击 **Try again** 重试。

[选择器](../examples/mobile/search/search.go)去掉输入首尾的空白字符，再转成小写作为 `soroi.Query` 的键。两个字符按完整名称匹配，三个及以上字符支持前缀匹配。[加载函数](../examples/mobile/search/places.go)等待 250 毫秒再发出请求。五分钟内再次搜索同一个词，命中新鲜结果时无需等待。

搜索词改变时，选择器关闭旧订阅，再调用 `Client.Cancel` 取消旧词的等待计时或 HTTP 请求。取消操作会影响该客户端上使用同一个键的所有调用方，因此选择器独占一个客户端。即使旧结果已经进入界面线程的队列，回调也会先检查查询句柄是否仍然有效，再决定是否更新界面。

## 验证示例

以下命令可在不打开窗口的情况下运行交互测试，包括收藏失败时的回退测试。

```sh
go -C examples/mobile test -race -tags ci ./...
```
