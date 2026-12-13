# Swarm with Bubble Tea

[简体中文](tui.zh-CN.md)

Swarm gives 10,000 simulated lights independent soroi subscriptions to a single formation. A Bubble Tea command checks every delivery before the terminal draws the next shape. The lights keep moving through an outage and a new formation can overtake a delayed reply.

## Complete example

Run the [complete example](../examples/tui/) from the repository root with Go 1.26 or later. Its module uses Bubble Tea v2.3.0 and the local soroi checkout. Use a UTF-8 terminal with Braille support, at least 70 columns and 20 rows. The source runs in memory.

```sh
cd examples/tui
go run .
```

| Action | Formation and state | Total loads | Discarded |
| --- | --- | ---: | ---: |
| Start | Saturn, live | 1 | 0 |
| Space | Helix, pushed to every light | 1 | 0 |
| X | Helix, stale after a failed refresh | 2 | 0 |
| X | Helix, live again | 3 | 0 |
| R | Heart, protected from the old helix reply | 4 | 1 |
| Space | Vortex, pushed to every light | 4 | 1 |

Press Q to exit. From `examples/tui`, run `go run . -demo` to play these steps automatically. Redirecting output skips animation delays. The last line of `go run . | cat` is

```text
10,000 lights   /   9,999 merged   /   4 loads   /   1 discarded  |  Set  /  New formation, zero extra loads
```

## Usage

### Subscribe the lights

In [swarm.go](../examples/tui/swarm.go), `s.load` returns a `formation` or a source error. Each call to `soroi.Query` immediately returns its own typed handle. All lights use the same client with a one-hour freshness window and the same `stage/main` key.

```go
s.lights[i] = soroi.Query(s.client, showKey, s.load)
```

The first response waits until every handle is registered. This controlled overlap produces 9,999 joins and one load. The count comes from `client.Stats().MergedRequests`. There are no network requests.

### Deliver updates to Bubble Tea

In [main.go](../examples/tui/main.go), `model.start` marks the model busy and returns a `tea.Cmd` for action `a`. The command waits for a settled snapshot from each handle's `Updates()` channel. Only one command touches the feed at a time.

```go
return func() tea.Msg {
	result, err := m.swarm.step(m.ctx, a)
	if err != nil {
		return err
	}
	return result
}
```

`Update` receives one verified report or an unexpected error. [The renderer](../examples/tui/sky.go) projects one point per confirmed light into Braille cells. Points can overlap. Animation ticks move the lights locally without reloading the formation. On exit the application cancels its commands and closes the client and all subscriptions.

### Reject a late response

In `swarm.advance`, the source commits the next plan. The following call to `soroi.Set` publishes it synchronously to the client and returns any write error.

```go
s.plan = (s.plan + 1) % (vortex + 1)
return soroi.Set(s.client, showKey, s.plan)
```

Space publishes directly. R first calls `Invalidate` and waits for the loader to capture the old plan. A channel holds that reply until the new plan is published. The loader deliberately returns after cancellation. Swarm counts a discard only after observing `EventResultDiscarded` with `ReasonSet` and checks that every light still shows the newer plan.

## Behavior and limitations

X toggles the source and calls `InvalidateAndWait`. An offline refresh returns an error, but every snapshot still has `HasData` and `Stale` set. X restores the source and refreshes again. Pushes and races are disabled while offline.

The load count includes failed and superseded work. The [event stream](events.en-US.md) has a bounded buffer. This example subscribes just for one isolated race. Use the [query state](queries.en-US.md) to determine the displayed data in a busy application.
