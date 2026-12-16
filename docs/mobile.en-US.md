# A train ticket on an unreliable connection

[简体中文](mobile.zh-CN.md)

Kumo Rail keeps a previously issued ticket on screen when the station connection fails. A passenger can still display the code while distinguishing the last known platform from a confirmed update.

## Run the preview

The [mobile example](../examples/mobile/) uses Fyne v2.8.3 in a separate Go module. On macOS, install Go 1.22 or later and the [Fyne development prerequisites](https://docs.fyne.io/started/quick/). Run from the repository root.

```sh
go -C examples/mobile run -tags mobile .
```

The application uses a local booking feed. No account or external service is required. Restart the application to repeat the sequence.

| Action | Expected result | Total booking loads |
| --- | --- | ---: |
| Open the trip | The confirmed departure platform is 16. | 1 |
| Select **Show ticket** | The code appears immediately. The platform check fails. **Last platform** shows 16 and an offline notice directs the passenger to station signs. | 2 |
| Select **Retry connection** | The same code remains visible. The platform changes to 18. | 3 |
| Select **Back to trip** | The trip shows platform 18 without a fourth load. | 3 |

<img src="../assets/soroi-mobile.gif" width="320" alt="Fyne mobile preview of an offline ticket and a platform change from 16 to 18" />

The recording uses Fyne's mobile preview on macOS. The touch markers show the three actions.

## How the ticket survives a refresh failure

[The journey](../examples/mobile/journey.go) owns a single `soroi.Query` subscription keyed by the reservation. Opening the ticket calls `client.Invalidate(bookingKey)`. The observed query refreshes in the background while `Snapshot()` still contains the previously loaded ticket. The application listens to `Updates()` and schedules rendering on the Fyne event thread with `fyne.Do`.

[The screen](../examples/mobile/screen.go) checks `HasData` independently of `Err`. When a refresh fails, the UI keeps the code and marks the platform as unconfirmed. A failed first load has no code to show and offers **Try again**. Returning to the overview reads the current snapshot of the same query.

## Scope and verification

The booking, connection failure and platform change are simulated. The QR code encodes only `SOROI-DEMO:K7V2H9` and has no travel validity. The client retains the last result in memory for this session. Applications that require access after a restart need separate persistent storage and ticket validity checks.

Run the interaction tests without opening a window.

```sh
go -C examples/mobile test -race -tags ci ./...
```
