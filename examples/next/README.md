# Waveform editor

Select a passage in *Afterglow*, loop it and export a WAV clip. The [Next.js page](app/page.tsx) requests different waveforms for the full track and the visible section. The [Go route](app/api/waveform/route.go) uses `soroi.Fetch` to share one scan of the audio samples across both views.

[Watch the recording with sound](../../assets/soroi-next.mp4) · [English guide](../../docs/next.en-US.md) · [简体中文](../../docs/next.zh-CN.md)

![Selecting, looping and exporting four seconds of Afterglow](../../assets/soroi-next.gif)

## Run

Use Go 1.24 or later, Node.js 24 and pnpm 11. From the repository root, run

```sh
cd examples/next
pnpm install --frozen-lockfile
pnpm dev
```

Open [localhost:3000](http://localhost:3000). The original 24-second [WAV track](app/api/waveform/afterglow-v1.wav) is bundled with the route.

1. Drag from **4s** to **8s** in the main waveform. Click **+** to zoom in around the selection.
2. Enable **Loop** and press **Play**. Use **Export clip** to save the four seconds as a WAV file.
3. Clear the selection and drag in the lower overview. Releasing the pointer loads a new view if the visible range changed.

With focus on the main waveform, **Space** toggles playback. The arrow keys move by 100 ms. Hold **Shift** while moving to extend a selection.

## Read the counters

On a fresh Go process, **Peak scans** reaches 1. If the second view arrives during the scan, **Joined** increases. If the scan has finished, **Cache hits** increases instead. Zooming reuses the [peak index](app/api/waveform/peaks.go) for up to an hour. Playback and clip export read the original samples directly.

The example uses Next.js 16.5.1 with Turbopack and the experimental [Go route convention](https://nextjs.org/docs/app/api-reference/file-conventions/route-go). Keep the repository checkout intact so the local Go module replacement resolves.

## Verify

In a second terminal, run the following commands from `examples/next`. Set `BASE_URL` if the server uses another port.

```sh
go test -race ./...
pnpm typecheck
pnpm test:e2e
```

To verify the production build, stop the development server, run `pnpm build && pnpm start` and repeat the HTTP tests.
