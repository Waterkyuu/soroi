# 使用 Bubble Tea 可视化查询压测

[English](bubbletea.en-US.md)

[终端压测控制台](../examples/bubbletea/) 使用实际生成的数据集运行 soroi，展示缓存复用、回源、资源限制和失败处理。Bubble Tea 管理界面消息循环，soroi 管理查询状态和加载。

## 运行控制台

独立示例模块需要 Go 1.26 或更高版本，通过 `replace` 使用仓库中的实现。核心库继续支持 Go 1.22。示例不需要数据库、Redis 服务或凭据。

```sh
git clone https://github.com/Waterkyuu/soroi.git
cd soroi/examples/bubbletea
go run .
```

默认界面在每个阶段标题下用两行淡色说明“正在做什么”和“重点看什么”，配两个相关指标和一条吞吐量曲线。按 `d` 切换到完整对比表和诊断数据，再按一次返回。包含 Go gopher 的引导界面需要至少 116 列、24 行；详情页需要 76 列、33 行。按 `a` 生成 1,000,000 条记录，每条包含 256 字节不可变数据，再以 64 个并发调用者运行九个场景。仅数据区约占 244 MiB，另外还需要记录头、缓存和运行时内存。窄窗口显示精简说明；放大窗口恢复引导布局和蓝色 Go gopher。

## 使用方式

### 选择与运行场景

使用 `j`/`k` 或方向键选择场景。回车、空格或 `r` 启动所选场景；运行过程中按这些键会停止新请求并等待已接纳的调用结束。`q` 或 ctrl+c 取消工作并在运行返回后退出。
`d` 只切换显示内容，不会启动、停止或重置当前运行。

每个场景独立拥有一个 Client。冷扫描和 LRU 场景使用有容量限制的缓存遍历源数据；热缓存场景预先填充工作集。其他场景展示热点加载合并、MaxAge 与闲置回收、失败重试与数据保留及恢复、Executor 过载、Batcher 批量回源，以及 Set/Update/失效操作。各场景复用同一份不可变源数据。

### 切换语言

界面默认使用简体中文，按 `l` 在中英文之间切换。阶段名称、说明、指标和操作提示会一起切换，当前压测、测量数据和曲线保持不变。

示例使用 `github.com/waterkyuu/go-intl` v0.2.0。翻译文件为 `examples/bubbletea/locales/en.json` 和 `zh-CN.json`，嵌入可执行文件后通过 `intl.LoadFS` 加载，并在每个界面创建时用 `intl.New` 编译一次。英文是回退语言。每个嵌套的场景对象集中保存 `title`（名称）、`activity`（正在做什么）和 `watch`（重点看什么）。两个 JSON 文件必须具有相同的词条键；命名参数通过所选的 `intl.Locale` 格式化。JSON 报告中的场景名称始终保留稳定的英文标识。

### 保存自动运行结果

`-auto` 无需键盘输入即可启动全部场景。`-report` 在结束后把配置和各场景的数值结果写入 JSON，父目录必须存在。以下使用 128 个调用者，每个场景接纳请求八秒：

```sh
go run . -auto -records 1000000 -payload 256 -workers 128 \
  -capacity 16384 -phase-duration 8s -report /tmp/soroi-stress.json
```

完成后保留最终表格两秒再退出。场景时长控制新请求接纳，实际耗时包含已接纳请求的排空时间。数据准备发生在计时之前，通过后台命令执行，不阻塞界面。

### 运行有限请求验证

`-headless` 使用同一个引擎但不绘制终端。正数 `-requests` 用每场景固定操作数替代时长限制：

```sh
go run . -headless -records 128 -payload 32 -workers 4 -capacity 8 \
  -requests 128 -report /tmp/soroi-smoke.json
python3 -c 'import json; r=json.load(open("/tmp/soroi-smoke.json")); print(r["Complete"], len(r["Phases"]), [p["Completed"] for p in r["Phases"]])'
```

最后一条命令预期输出：

```text
True 9 [128, 128, 128, 128, 128, 128, 128, 128, 128]
```

第一条命令同时输出完整 JSON。有限的小型运行不保证发生定时过期或过载。有限请求模式下，恢复场景始终启用失败注入，使测试断言不依赖真实时间。

## 配置说明

[示例 README](../examples/bubbletea/) 列出全部参数和场景。默认配置为百万条记录、每条 256 字节、64 个调用者、每场景六秒、有界缓存容量 16,384、模拟回源延迟 2 ms。调用者范围为 1..4096，回源延迟范围为 0..1s。数据区加保守估算的记录头限制为 1 GiB；缓存和运行时内存另外计算。

## 指标契约

| 指标 | 含义 |
| --- | --- |
| hits、misses、命中率 | `Client.Stats()` 中实际的 Fetch 新鲜缓存决策 |
| shared loads、merged | 核心共享加载及加入既有加载的调用者 |
| source callbacks、records | 独立统计的物理后端调用和请求记录数 |
| 表格 ops/s | 已完成调用总数除以场景实际耗时 |
| 吞吐量波动 | 仅显示当前场景，每 200 ms 采样已完成调用数的变化，右侧数值为最近一次采样的速率。切换场景会清空曲线；`-- op/s` 表示尚未取得采样区间数据。 |
| p50/p95/p99 | 所有结果的延迟，按微秒二次幂桶估算上界 |
| success p99 | 仅成功调用的延迟，排除快速拒绝 |
| entries、LRU、age、idle GC | 实际保留条目与移除统计 |
| active、queued、rejected | 执行容量占用、排队和拒绝 |
| retained | 失败后仍保留可用旧数据的读取 |
| updates | key 零的三个原生订阅实际接收的通知 |
| heap、Go GC、goroutines | 整个进程的资源，包括源数据集 |

Set、Update、GetState 和订阅通知不算缓存命中。一个批量回调可以返回多条记录。主动注入的回源失败和过载拒绝与数据损坏分开统计。每次成功返回数据的调用检查 ID、长度和数据首尾字节，不对所有字节逐一计算哈希。

## 所有权与消息循环

后台工作协程执行查询，只有 Bubble Tea 的 `Update` 修改显示状态。每秒五条遥测消息复制有界计数和图表，单次请求不会向界面投递消息。直方图使用固定内存，每个滚动图最多保留六十个采样点。

每个场景拥有自己的 Client、可选 Batcher 和 key 零的三个禁用自动加载的 QueryHandle。通知读取协程持续消费直到句柄关闭，慢消费者可能跳过中间状态。被订阅的 key 不参与闲置回收。停止接纳后，等待调用结束、关闭订阅、保存最终统计，再通过 Client.Close 释放缓存。源数据保持不可变，各场景共享它；本地写入替换记录值。

## 错误处理与限制

无效参数在准备数据前被拒绝，报告写入错误会返回。取消会生成 `Complete: false` 的部分报告。注入失败和拒绝是场景的预期结果，返回记录校验失败会停止整个运行并返回错误。

这是包含终端与遥测开销的闭环合成集成负载，不是缓存微基准，也不代表生产延迟。冷扫描与 LRU 场景有意重复相同的全 key 空间分布。示例模拟源延迟和失败，但缓存、重试、批处理和执行预算均由实际 soroi 实现处理。

## 验证

在 `examples/bubbletea` 目录运行：

```sh
go vet ./...
go test -race ./... -count=1
go build -o /tmp/soroi-bubbletea .
```

测试覆盖配置边界、数据校验、有限真实查询场景、受控加载合并、报告输出、终端尺寸、取消，以及实际 Bubble Tea 消息循环。
