# Serve a PNG from a Next.js Go route

[简体中文](next.zh-CN.md)

Fractal lab requests the same Julia set ten times. The Go route uses soroi to render and encode one PNG, then returns the bytes to each caller. Switch presets to see which requests can share work.

## Complete example

Run [Fractal lab](../examples/next/) from the repository root with Go 1.24 or later, Node.js 24 and pnpm 11. [Next.js 16.5.1](https://nextjs.org/docs/app/api-reference/file-conventions/route-go) treats Go routes as experimental. The example enables `experimental.goRoutes` and sets `turbopack.root` to the repository root so that Turbopack can resolve the local soroi module in `../..`.

```sh
cd examples/next
pnpm install --frozen-lockfile
pnpm dev
```

Open [localhost:3000](http://localhost:3000) on a fresh server. The page requests `GET /api/fractal?preset=spiral` ten times. The table shows one browser run with no other traffic. Complete all three actions within one minute.

| Action | Renders | Merged | Cache hits |
| --- | ---: | ---: | ---: |
| Open the page | 1 | 5 | 4 |
| Click **Send 10 requests** | 1 | 5 | 14 |
| Select **Coral** | 2 | 10 | 18 |

Requests arriving during a render join it. Later requests reuse the finished PNG. The split varies with scheduling. For the first batch, **Merged** and **Cache hits** add up to nine.

## Usage

### Share one client across requests

In [route.go](../examples/next/app/api/fractal/route.go), Next.js calls the exported `GET` function. The handler captures one client at package initialization. Creating it performs no rendering or network I/O. The Go process owns the client for its lifetime. In [tests](../examples/next/app/api/fractal/route_test.go), each test owns and closes its own client.

```go
var serveFractal = newHandler(soroi.NewClient(soroi.Options{StaleTime: time.Minute}))

// GET serves a Julia set through the Next.js App Router.
func GET(w http.ResponseWriter, r *http.Request) {
	serveFractal(w, r)
}
```

### Cache the encoded image by preset

Inside `newHandler`, the validated preset selects a complex constant `c` for the [renderer](../examples/next/app/api/fractal/render.go). The fixed dimensions and palette leave only three possible keys. `soroi.Fetch` infers `[]byte` from the loader and waits for the result. The handler treats the returned bytes as immutable.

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

The request context lets a disconnected caller stop waiting. The renderer checks the shared load context between rows. An unknown or missing preset returns HTTP 400 before any cache lookup. A render failure returns HTTP 500 to a connected caller.

### Verify reuse over HTTP

On a fresh server, run these commands before opening the page. Each response has `Cache-Control: no-store`, so both requests reach Go.

```sh
curl -sS -D - -o /dev/null 'http://localhost:3000/api/fractal?preset=spiral'
curl -sS -D - -o /dev/null 'http://localhost:3000/api/fractal?preset=spiral'
```

| Header from `client.Stats()` | First response | Second response |
| --- | ---: | ---: |
| `X-Soroi-Loads` | 1 | 1 |
| `X-Soroi-Merged` | 0 | 0 |
| `X-Soroi-Hits` | 0 | 1 |

## Behavior and limitations

The counters cover all presets and callers of this client. After one minute, the next request for that key starts another render. A process restart or development rebuild resets the in-memory cache and counters. Separate instances render independently. If callers can choose image dimensions or palettes, include them in the key and bound the number of retained entries.

See [query options](query-options.en-US.md) for freshness policies and [cache management](cache.en-US.md) for retention limits.
