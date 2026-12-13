# Desktop examples with soroi and MyGo

This native desktop app uses MyGo `v1.0.0-beta.10` and the soroi library from this checkout. It demonstrates cached pagination, automatic refresh after a project review changes, and merging concurrent requests for the same key. The examples use local sample data with simulated request latency.

## Run

With Go 1.27.3 or later, run from the repository root:

```sh
cd examples/desktop
go run .
```

Run the desktop example tests with `go test -race ./...` from this directory.

## Pagination

1. Click **Open projects**. Page 1 shows a skeleton, then its rows. **Source requests** shows `1`.
2. Click **2**. Page 2 shows the skeleton, then its rows. The counter increases to `2`.
3. Click **Previous**. Page 1 appears immediately with **soroi cache hit** and the counter stays at `2`.
4. Click **Back to home**, then **Open projects**. Page 1 appears immediately again and the counter stays at `2`.

[Watch the desktop recording (MP4)](../../assets/soroi-mygo-cache.mp4) · [README animation (GIF)](../../assets/soroi-mygo-cache.gif)

Pagination uses the window's shared `soroi.Client`. Each page subscribes with `soroi.Query` and its own key, such as `projects/page/1`. The view reads `Snapshot()` when it mounts, so cached rows can appear in the first frame. `Updates()` delivers later states to the MyGo UI thread for the skeleton and loaded rows. Changing pages or leaving the route closes the subscription. This client keeps results fresh for ten minutes and lives until the app exits.

## Automatic refresh by tag

1. Click **Open auto-refresh** and wait for both cards to load. **Project details** shows **In review** and **Review summary** shows one project awaiting approval.
2. Click **Approve project**. Both cards show **Refreshing** and keep their previous values visible.
3. Watch the cards update as their individual requests return. Project details changes to **Approved** and the pending count drops to `0`. **Reopen review** repeats the process in reverse.

[Watch the automatic refresh recording (MP4)](../../assets/soroi-mygo-auto-refresh.mp4) · [README animation (GIF)](../../assets/soroi-mygo-auto-refresh.gif)

The detail query uses `review/project/northstar` and the count query uses `review/pending-count`. Both register the tag `project:northstar` and keep an enabled subscription while the route is visible. After saving the approval, the app calls `client.Invalidate(soroi.QueryFilter{Tags: []string{"project:northstar"}})` once. soroi retains each cached result during its background refresh and publishes the new value to the corresponding card.

## Request merging

1. Click **Open request merging**. The overview, project picker, and quick preview request the same page. Each card shows a loading skeleton.
2. The counters show three view requests, two merged requests, and one source load. All three cards display the result when the source responds.
3. Click **Run again** to repeat the example with an empty cache.

[Watch the request merging recording (MP4)](../../assets/soroi-mygo-request-merging.mp4) · [README animation (GIF)](../../assets/soroi-mygo-request-merging.gif)

Each run creates a `soroi.Client` shared by three enabled `soroi.Query` handles for `projects/page/1`. The example registers all three handles before allowing its sample source to respond. The first handle starts the load and the other two join that in-flight operation. `Stats().MergedRequests` counts the two joins and `Stats().Loads` counts the single load. A repeat or route exit closes the run's client.
