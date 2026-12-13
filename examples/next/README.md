# Fractal lab

The [Next.js Go route](app/api/fractal/route.go) uses soroi to share one [Julia set render](app/api/fractal/render.go) across ten concurrent requests. The [React page written in TypeScript](app/page.tsx) reads the actual counters from the PNG response headers.

## Run

Use Go 1.24+, Node.js 24 and pnpm 11. From the repository root, run

```sh
cd examples/next
pnpm install --frozen-lockfile
pnpm dev
```

Open [localhost:3000](http://localhost:3000). On a fresh server, **Renders** starts at 1 and **Merged** plus **Cache hits** totals 9. Click **Send 10 requests** within a minute to add ten hits. Select **Coral** or **Lace** to render a different key.

The counters cover all requests to this route in the current Go process. Restarting it clears the cache. The example uses Next.js 16.5.1 with Turbopack and the experimental [route.go convention](https://nextjs.org/docs/app/api-reference/file-conventions/route-go). Keep the repository checkout intact so that the local Go module replacement resolves.

## Verify

From a second terminal in `examples/next`, run the following checks with no other traffic. Set `BASE_URL` if the server uses another port.

```sh
go test -race ./...
pnpm typecheck
pnpm test:e2e
curl -sS -D - -o /dev/null 'http://localhost:3000/api/fractal?preset=spiral'
```

To test the compiled route, stop the development server, run `pnpm build && pnpm start` and repeat the checks.

[English guide](../../docs/next.en-US.md) · [简体中文](../../docs/next.zh-CN.md)
