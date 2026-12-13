# 在 Next.js Go 路由中返回 PNG

[English](next.en-US.md)

Fractal lab 对同一张 Julia 集分形图发出 10 个请求。Go 路由通过 soroi 只渲染并编码一次 PNG，再把图片字节分别返回给每个调用方。切换预设可以观察哪些请求能共享计算结果。

## 完整示例

从仓库根目录运行 [Fractal lab](../examples/next/)，使用 Go 1.24 或更高版本、Node.js 24 和 pnpm 11。[Next.js 16.5.1](https://nextjs.org/docs/app/api-reference/file-conventions/route-go) 的 Go 路由仍处于实验阶段。示例启用 `experimental.goRoutes`，并将 `turbopack.root` 设为仓库根目录，让 Turbopack 能解析 `../..` 指向的本地 soroi 模块。

```sh
cd examples/next
pnpm install --frozen-lockfile
pnpm dev
```

服务启动后打开 [localhost:3000](http://localhost:3000)。页面会发送 10 次 `GET /api/fractal?preset=spiral`。下表记录了没有其他流量时的一次浏览器实测结果。请在一分钟内完成三个操作。

| 操作 | 渲染次数（Renders） | 合并次数（Merged） | 缓存命中（Cache hits） |
| --- | ---: | ---: | ---: |
| 打开页面 | 1 | 5 | 4 |
| 点击 **Send 10 requests** | 1 | 5 | 14 |
| 选择 **Coral** | 2 | 10 | 18 |

渲染期间到达的请求加入正在进行的计算，稍后到达的请求直接复用已生成的 PNG。两类请求的比例取决于调度顺序，首批请求的合并次数和缓存命中次数之和为 9。

## 使用方式

### 跨请求共享客户端

Next.js 调用 [route.go](../examples/next/app/api/fractal/route.go) 导出的 `GET` 函数。包初始化时，处理器绑定一个客户端，此时不会渲染图片或发起网络请求。客户端的生命周期与 Go 进程一致。[测试](../examples/next/app/api/fractal/route_test.go)各自创建并关闭独立的客户端。

```go
var serveFractal = newHandler(soroi.NewClient(soroi.Options{StaleTime: time.Minute}))

// GET serves a Julia set through the Next.js App Router.
func GET(w http.ResponseWriter, r *http.Request) {
	serveFractal(w, r)
}
```

### 按预设缓存编码后的图片

在 `newHandler` 内，校验通过的预设决定了[渲染器](../examples/next/app/api/fractal/render.go)使用的复常数 `c`。图片尺寸与配色固定，因此只有三个可能的缓存键。`soroi.Fetch` 根据加载函数推断出结果类型 `[]byte`，等待结果返回。处理器只读取返回的字节，不会修改它们。

```go
data, err := soroi.Fetch(
	r.Context(),
	client,
	preset,
	func(ctx context.Context) ([]byte, error) {
		return render(ctx, c)
	},
)
if err != nil {
	if r.Context().Err() == nil {
		http.Error(w, "render failed", http.StatusInternalServerError)
	}
	return
}
```

请求上下文允许已断开连接的调用方停止等待。渲染器每绘制一行都会检查共享加载上下文。缺少预设或预设无效时，处理器在查询缓存前返回 HTTP 400。渲染失败时，仍保持连接的调用方收到 HTTP 500。

### 通过 HTTP 验证缓存复用

重新启动服务，在打开页面前运行以下命令。每个响应都带有 `Cache-Control: no-store`，两次请求都会到达 Go 路由。

```sh
curl -sS -D - -o /dev/null 'http://localhost:3000/api/fractal?preset=spiral'
curl -sS -D - -o /dev/null 'http://localhost:3000/api/fractal?preset=spiral'
```

| 来自 `client.Stats()` 的响应头 | 第一次响应 | 第二次响应 |
| --- | ---: | ---: |
| `X-Soroi-Loads` | 1 | 1 |
| `X-Soroi-Merged` | 0 | 0 |
| `X-Soroi-Hits` | 0 | 1 |

## 行为与限制

计数覆盖该客户端的所有预设和调用方。一分钟后，下次请求该键时会重新渲染。进程重启或开发模式重新编译会重置内存缓存与计数。不同实例各自渲染。如果允许调用方指定尺寸或配色，应将这些参数纳入缓存键，并限制保留的条目数量。

新鲜期策略见[查询选项](query-options.zh-CN.md)，保留上限见[缓存管理](cache.zh-CN.md)。
