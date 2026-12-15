# Share waveform analysis in a Next.js Go route

[简体中文](next.zh-CN.md)

The [waveform editor](../examples/next/) shows a 24-second track and a zoomed-in section. Each view needs a different number of peaks over a different time range. The Go route scans the audio once and uses the same peak index to draw both views.

## Run the editor

Use Go 1.24 or later, Node.js 24 and pnpm 11. From the repository root, run

```sh
cd examples/next
pnpm install --frozen-lockfile
pnpm dev
```

Open [localhost:3000](http://localhost:3000). Drag across seconds 4–8 of the main waveform, zoom in with **+**, enable **Loop** and press **Play**. Zoom out twice and select **Export clip**. The resulting WAV contains the original 96,000 samples from that interval.

The [recording with sound](../assets/soroi-next.mp4) shows a fresh production process with no other traffic.

| Action | Peak scans | Joined | Cache hits |
| --- | ---: | ---: | ---: |
| Open the overview and the 2× detail view | 1 | 1 | 0 |
| Select the clip and zoom to 4× | 1 | 1 | 1 |
| Zoom back to 2× and then 1× | 1 | 1 | 3 |
| Export the clip | 1 | 1 | 3 |

A request that arrives during analysis joins the scan. If the scan finishes first, the second request counts as a cache hit. The counters come from `client.Stats()` and include every caller in the Go process.

## Verify the HTTP responses

On a fresh server, run both commands before opening the page. Both responses use `Cache-Control: no-store`.

```sh
curl -fsS 'http://localhost:3000/api/waveform?start=4000&end=8000&bins=4'
curl -fsS 'http://localhost:3000/api/waveform?start=4000&end=8000&bins=2'
```

The second view combines each pair of bins by taking the larger amplitude. Only `hits` increases.

```jsonl
{"duration":24000,"peaks":[25861,24622,21733,18743],"scans":1,"hits":0,"merged":0}
{"duration":24000,"peaks":[25861,21733],"scans":1,"hits":1,"merged":0}
```

## Choose the cache key

The [page](../examples/next/app/page.tsx) requests 180 bins for the full track and 480 for the first 12 seconds. In the [Go route](../examples/next/app/api/waveform/route.go), both requests use the track version as the key. The [analyzer](../examples/next/app/api/waveform/peaks.go) takes the largest absolute sample value in each millisecond. The handler reads the requested slice of this immutable index and reduces it to the display width.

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

The route shares a single client with `StaleTime: time.Hour`. A new range or resolution reuses a fresh index. Changing the source audio or analysis algorithm requires a new key. Restarting the process clears the cache and counters. Separate instances maintain independent caches.

## Request limits

- `GET /api/waveform` accepts integer millisecond bounds `0 <= start < end <= 24000`. The range includes `start` and excludes `end`. The default covers the full track.
- `bins` ranges from 1 to `min(1024, end-start)` and defaults to `min(512, end-start)`. Each JSON peak is an integer from 0 to 32768.
- `format=wav` serves the original samples for playback or export and skips peak analysis. The route assumes the bundled 24 kHz, 16-bit mono PCM file with a 44-byte header. It accepts no uploads.
- Invalid ranges, invalid waveform bin counts and unsupported formats return HTTP 400. Analysis failures return HTTP 500 to connected callers.

[Next.js 16.5.1](https://nextjs.org/docs/app/api-reference/file-conventions/route-go) treats Go routes as experimental. The [configuration](../examples/next/next.config.ts) enables `experimental.goRoutes` and sets `turbopack.root` to the repository root so the local soroi module resolves.
