# Command-line examples

## Wait for an HTTP service

Use [waitfor](waitfor/main.go) in a shell script to run the next step as soon as an HTTP endpoint responds with a 2xx status. Run these commands from the repository root.

Start the [catalog server](../server/) in one terminal.

```sh
go run ./examples/server -port 8080
```

In another terminal, wait for the server to accept requests before fetching the product.

```sh
go run ./examples/cli/waitfor http://127.0.0.1:8080/stats &&
  curl -fsS http://127.0.0.1:8080/products/retro
```

```text
Ready: 200 OK
{"sku":"retro","name":"Retro","description":"A maple deck with a mellow concave for cruising city streets.","width":8.25}
```

`waitfor` writes the status to stderr so only the product JSON goes to stdout. On failure it exits with status 1 and the shell skips `curl`.

The loader performs one GET per attempt. `soroi.Fetch` retries a refused connection or HTTP 502, 503 or 504 after one second. The 30-second timeout covers all attempts and delays. Other failures, including redirects and HTTP 404, stop the command immediately.

The catalog's `/stats` route confirms that the HTTP server is responding. For a service with a dedicated readiness endpoint, pass that URL to check the dependencies it monitors.

## Matchday with soroi

10,000 viewers open live scores for 100 matches. The first scores arrive in **one bulk call**. When a stoppage-time goal changes match 42, only its 100 viewers receive an update.

Run from the repository root with Go 1.22 or later. The score feed runs in memory and requires no server or credentials.

```sh
go run ./examples/cli
```

![Rex replay of 10,000 subscriptions sharing one bulk score request and a late goal reaching 100 viewers](../../assets/soroi-cli-matchday.gif)

[Watch the 12-second Rex recording (MP4)](../../assets/soroi-cli-matchday.mp4)

```text
  soroi   /   MATCHDAY                                  LOCAL REPLAY
  ------------------------------------------------------------------
  10,000 viewers      |  Query     9,900 merged into active loads
     100 match keys   |  Batcher   distinct keys grouped together
       1 bulk call    |  Updates   all viewers have scores

  MATCH #42   /   North vs South                            FEED CALLS
  ------------------------------------------------------------------
  88'    RELOAD    1-1   10,000 cache hits                      +0
  89'    OFFLINE   1-1   10,000 still show the last score       +1
  90'    LIVE      1-1   10,000 live again                      +1
  90+4'  GOAL      1-1 -> 2-1   100 updated / 9,900 untouched   +0
  ------------------------------------------------------------------
  FULL TIME   10,000 viewers   /   3 feed calls including the outage
```

The score column follows match 42. The counts cover all matches. Each `+` shows how many additional calls reached the feed during that event. The three calls were the initial load, the failed refresh, and the successful refresh.

### How 10,000 subscriptions become one call

The key line in [main.go](main.go) connects two independent operations.

```go
audience[i] = soroi.Query(client, id, batch.Fetcher(id))
```

1. **Share the work for one match.** Each viewer gets a separate handle. The first viewer for each ID starts a load. The other 99 join it, so `client.Stats()` reports 100 loads and 9,900 merged requests.
2. **Group different matches.** The shared batcher collects the 100 distinct IDs and passes them to [one bulk callback](score_feed.go). The callback returns a result per ID. Each match keeps its own cached score and subscribers.

### What happens after kickoff

| Event | Application code | What the replay checks |
| --- | --- | --- |
| Reload | `soroi.Fetch` for each viewer | All 10,000 reads hit the fresh cache. |
| Outage | `client.InvalidateAndWait` while the feed fails | Every viewer receives an error and a stale score with `HasData` still true. |
| Recovery | `client.InvalidateAndWait` after restoring the feed | One bulk refresh clears the errors for all viewers. |
| Goal | `soroi.Set(client, featured, goal)` | The push already contains the score. Only the 100 handles for match 42 receive it, with no new read. |

[Subscriber checks](subscribers.go) read the actual `Updates()` channels between events. [Replay tests](matchday_test.go) verify the call counts and the final score.

### Reproducing the numbers

The replay creates 10,000 subscriptions in one process. It holds the first response until every viewer has subscribed. Each refresh requests all 100 keys, so reaching `MaxBatchSize` triggers dispatch immediately. The one-minute `Wait` is a fallback for this controlled workload. For real traffic, choose a short collection window within the request latency budget. Requests that arrive in different windows can produce multiple batches.

The match clock and outage are simulated. The counters measure soroi operations and local feed invocations. They do not measure network throughput. Redirecting output skips the presentation delays and colors.

## Batch project lookups over HTTP

This example uses `soroi.Batcher.LoadMany` to send a list of project IDs to a bulk HTTP endpoint and print one result per input position. The command starts its own loopback fixture and needs no external service.

```sh
go run ./examples/cli 101 102 101 103 104 102
```

![Rex terminal recording showing six results from one batch request](../../assets/soroi-cli-batching.gif)

[Watch the Rex window recording (MP4)](../../assets/soroi-cli-batching.mp4)

```text
POST /projects/batch  ids=[101,102,103,104]

101 Atlas    active
102 Beacon   in review
101 Atlas    active
103 Canopy   active
104 Drift    planned
102 Beacon   in review

6 results · 4 unique IDs · 1 backend request
```

The fixture prints the actual JSON body it received. The CLI passes all six IDs to `LoadMany` and sets `MaxBatchSize` to the input length. soroi sends each distinct ID once and returns the result for every original position in input order. Unknown project IDs produce per-row errors while valid rows remain in the output. The command exits with an error when any lookup fails.

To build the `project-check` executable, run `go build -o /tmp/project-check ./examples/cli` from the repository root.
