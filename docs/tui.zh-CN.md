# 用 Bubble Tea 运行 Swarm 灯光秀

[English](tui.en-US.md)

Swarm 为 10,000 盏模拟灯分别创建 soroi 订阅，共享同一个队形。Bubble Tea 命令核对每盏灯收到的更新后，终端才绘制新队形。断源时灯阵继续转动，还可以让新队形抢先于迟到的旧响应生效。

## 完整示例

在仓库根目录使用 Go 1.26 或更高版本运行[完整示例](../examples/tui/)。独立模块使用 Bubble Tea v2.3.0 和本地 soroi 源码。终端需要支持 UTF-8 和盲文字符，至少 70 列、20 行。数据源在内存中运行。

```sh
cd examples/tui
go run .
```

| 操作 | 队形和状态 | 累计加载 | 丢弃次数 |
| --- | --- | ---: | ---: |
| 启动 | 土星，在线 | 1 | 0 |
| 空格 | 双螺旋，推送给全部灯 | 1 | 0 |
| X | 双螺旋，刷新失败后保留旧数据 | 2 | 0 |
| X | 双螺旋，恢复在线 | 3 | 0 |
| R | 心形，迟到的双螺旋响应未覆盖新队形 | 4 | 1 |
| 空格 | 旋涡，推送给全部灯 | 4 | 1 |

按 Q 退出。在 `examples/tui` 下运行 `go run . -demo` 自动播放上述步骤。重定向输出会跳过动画等待。`go run . | cat` 的最后一行为

```text
10,000 lights   /   9,999 merged   /   4 loads   /   1 discarded  |  Set  /  New formation, zero extra loads
```

## 使用方式

### 让每盏灯订阅队形

在 [swarm.go](../examples/tui/swarm.go) 中，`s.load` 返回一个 `formation` 值或数据源错误。每次调用 `soroi.Query` 都会立即返回独立的类型化句柄。所有灯共用一个新鲜期为一小时的客户端，查询键都是 `stage/main`。

```go
s.lights[i] = soroi.Query(s.client, showKey, s.load)
```

首个响应等待全部句柄注册完毕后才返回。在这个受控场景下，9,999 个订阅加入首次加载。合并次数来自 `client.Stats().MergedRequests`。整个过程不发送网络请求。

### 将更新送入 Bubble Tea

在 [main.go](../examples/tui/main.go) 中，`model.start` 把模型标为忙碌，并为操作 `a` 返回一个 `tea.Cmd`。命令从每个句柄的 `Updates()` 通道等待加载结束后的最新快照。同一时间只有一个命令操作数据源。

```go
return func() tea.Msg {
	result, err := m.swarm.step(m.ctx, a)
	if err != nil {
		return err
	}
	return result
}
```

`Update` 接收一份核对完成的报告或意外错误。[渲染器](../examples/tui/sky.go)把每盏已确认的灯投影为一个点，多个点可能落在同一个盲文字符单元内。动画帧只在本地移动这些点，无需重新加载队形。应用退出时取消命令，关闭客户端及全部订阅。

### 拒绝迟到的响应

`swarm.advance` 先在数据源中保存下一份队形。随后调用 `soroi.Set`，同步将该值发布到客户端并返回可能的写入错误。

```go
s.plan = (s.plan + 1) % (vortex + 1)
return soroi.Set(s.client, showKey, s.plan)
```

空格直接发布队形。R 先调用 `Invalidate`，等加载函数读到旧队形，再用通道拦住响应，直到新队形发布才放行。示例故意让加载函数在收到取消信号后仍返回旧值。只有收到原因为 `ReasonSet` 的 `EventResultDiscarded` 事件，示例才增加丢弃计数，并检查所有灯是否仍然显示新队形。

## 行为与限制

X 切换数据源状态并调用 `InvalidateAndWait`。离线刷新返回错误，每个快照的 `HasData` 和 `Stale` 仍为真。再次按 X 恢复数据源并刷新。离线期间禁用推送和竞态演示。

加载次数包含失败和被取代的请求。[事件流](events.zh-CN.md)的缓冲区有容量限制。示例只在一次独立竞态期间订阅事件。高流量应用应依据[查询状态](queries.zh-CN.md)决定显示的数据。
