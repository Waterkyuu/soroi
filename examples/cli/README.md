# Batch project lookups from a CLI

This example uses `soroi.Batcher.LoadMany` to send a list of project IDs to a bulk HTTP endpoint and print one result per input position. The command starts its own loopback fixture and needs no external service.

## Run

From the repository root with Go 1.22 or later:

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
