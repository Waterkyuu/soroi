# Swarm

10,000 lights. One source load. Press **R** to let a delayed response race a newer formation, then check which one all 10,000 subscribers received.

![Swarm changes from Saturn to a helix, retains it through an outage and rejects an old reply after a heart appears](../../assets/soroi-tui-swarm.gif)

[Watch the 17-second terminal recording (MP4)](../../assets/soroi-tui-swarm.mp4)

## Run

Use Go 1.26+ and a UTF-8 terminal with Braille glyphs. The screen needs at least 70 columns and 20 rows. The recording uses 100 by 32. Run from the repository root.

```sh
cd examples/tui
go run .
```

| Key | Action | Watch for |
| --- | --- | --- |
| Space | Push the next formation with `soroi.Set` | The shape changes while the load count stays fixed. |
| X | Cut the simulated feed and refresh | The lights turn amber and keep moving with stale data. |
| X again | Restore the feed and refresh | One shared load clears the errors. |
| R | Pause a refresh, push a new plan and release the old reply | The discard count increases and the new plan stays visible. |
| Q | Quit | The client closes all subscriptions. |

Only reconnect and quit are available offline. Use `go run . -demo` for a single automatic show. Redirecting stdout runs the same six stages as a plain-text replay without animation delays. The recording uses keyboard controls and adds a final Space to return to Saturn.

## What the counters mean

[The feed](swarm.go) holds the first response until all 10,000 independent `Query` handles have subscribed to one key. Each command checks every handle's `Updates()` channel. Loads and merges come from `client.Stats()`. Discards count only `EventResultDiscarded` events with `ReasonSet` during the controlled race.

[Bubble Tea](main.go) runs one query command at a time. [The projection](sky.go) moves lights locally between updates. Multiple points can share a terminal cell. The simulation needs no network service and makes no throughput claim.

Run `go test -race ./...` in this directory. The [English guide](../../docs/tui.en-US.md) and [Chinese guide](../../docs/tui.zh-CN.md) explain the command loop and ordering guarantees.
