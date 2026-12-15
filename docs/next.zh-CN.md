# 在 Next.js Go 路由中复用音频波形分析结果

[English](next.en-US.md)

[波形编辑器](../examples/next/)同时显示 24 秒的全曲概览和放大的局部波形。两个视图需要的时间范围和峰值数量都不同。Go 路由只扫描一次音频，再从同一份峰值索引生成两个视图。

## 运行编辑器

使用 Go 1.24 或更高版本、Node.js 24 和 pnpm 11。在仓库根目录执行以下命令。

```sh
cd examples/next
pnpm install --frozen-lockfile
pnpm dev
```

打开 [localhost:3000](http://localhost:3000)。在主波形上从第 4 秒拖到第 8 秒，点击 **+** 放大选区，启用 **Loop** 后点击 **Play** 循环试听。缩小两次，再点击 **Export clip**。导出的 WAV 包含这段音频全部 96,000 个原始采样。

[有声录屏](../assets/soroi-next.mp4)使用刚启动的生产构建，录制期间没有其他访问。各步骤的累计计数如下。

| 操作 | 整曲扫描次数 (Peak scans) | 合并请求数 (Joined) | 缓存命中数 (Cache hits) |
| --- | ---: | ---: | ---: |
| 打开全曲概览和 2 倍局部视图 | 1 | 1 | 0 |
| 选取片段并放大到 4 倍 | 1 | 1 | 1 |
| 依次缩小到 2 倍和 1 倍 | 1 | 1 | 3 |
| 导出片段 | 1 | 1 | 3 |

第二个请求在扫描期间到达时，会加入正在进行的扫描。如果扫描已经完成，这次请求会计为一次缓存命中。计数来自 `client.Stats()`，涵盖当前 Go 进程中的所有调用方。

## 验证 HTTP 响应

重新启动服务，在打开页面之前依次执行以下命令。两个响应都设置了 `Cache-Control: no-store`。

```sh
curl -fsS 'http://localhost:3000/api/waveform?start=4000&end=8000&bins=4'
curl -fsS 'http://localhost:3000/api/waveform?start=4000&end=8000&bins=2'
```

第二个视图把相邻的两个区间合为一组，取其中较大的振幅。只有 `hits` 计数增加。

```jsonl
{"duration":24000,"peaks":[25861,24622,21733,18743],"scans":1,"hits":0,"merged":0}
{"duration":24000,"peaks":[25861,21733],"scans":1,"hits":1,"merged":0}
```

## 选择缓存键

[页面](../examples/next/app/page.tsx)为全曲请求 180 个峰值，为前 12 秒请求 480 个峰值。[Go 路由](../examples/next/app/api/waveform/route.go)对两个请求都使用音轨版本作为缓存键。[分析函数](../examples/next/app/api/waveform/peaks.go)取每毫秒内采样绝对值的最大值，生成只读索引。处理函数从索引中截取请求的时间范围，再按显示宽度聚合峰值。

```go
peaks, err := soroi.Fetch(
	r.Context(),
	client,
	"afterglow-v1",
	func(ctx context.Context) ([]int, error) { return scan(ctx, pcm) },
)
if err != nil {
	if r.Context().Err() == nil {
		http.Error(w, "analysis failed", http.StatusInternalServerError)
	}
	return
}
display := reduce(peaks[start:end], bins)
```

路由共享一个配置了 `StaleTime: time.Hour` 的客户端。一小时内改变时间范围或分辨率都能复用索引。更换音频或分析算法时需要更新缓存键。进程重启会清空缓存和计数，各实例的缓存相互独立。

## 请求范围与限制

- `GET /api/waveform` 接受整数毫秒参数，满足 `0 <= start < end <= 24000`。区间包含起点，不包含终点，默认覆盖全曲。
- `bins` 的范围为 1 到 `min(1024, end-start)`，默认值为 `min(512, end-start)`。JSON 中的峰值为 0 到 32768 之间的整数。
- `format=wav` 直接返回播放或导出所需的原始采样，跳过峰值分析。路由只处理内置的 24 kHz、16 位单声道 PCM 文件，文件头为 44 字节，不接受上传。
- 时间范围无效、波形区间数无效或格式不受支持时返回 HTTP 400。分析失败时，仍处于连接状态的调用方收到 HTTP 500。

[Next.js 16.5.1](https://nextjs.org/docs/app/api-reference/file-conventions/route-go) 的 Go 路由仍为实验性功能。[示例配置](../examples/next/next.config.ts)启用 `experimental.goRoutes`，并将 `turbopack.root` 设置为仓库根目录，以便解析本地 soroi 模块。
