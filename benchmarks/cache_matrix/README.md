# Cache performance matrix

Use this command after each performance optimization to compare every required
cache workload with its pre-optimization version. AI agents must complete this
comparison before committing an optimization, as specified in the
[performance optimization standard](../../references/performance-optimization.md).

## Run a comparison

Requirements: Go matching the repository's minimum version or later, Git, tar,
and Task. The runner itself uses only the Go standard library.

Record the baseline before editing code:

```sh
git rev-parse HEAD
```

After implementing the change, run `task fmt`, review formatting, then run
`task lint`, `task test`, and `task build`, in that order. Stage only the intended
files using explicit paths. From the repository root, run:

```sh
task bench-cache BASELINE=<pre-optimization-commit>
```

The candidate is the immutable Git index tree, including staged new source files.
Unstaged tracked changes and untracked Go sources are rejected. The runner does
not stage files, commit, switch branches, or modify the working tree's source.
The candidate's benchmark file is copied into the baseline export so both builds
use exactly the same harness. A baseline that cannot compile with that public
API harness fails explicitly.

Expected completion message:

```text
Complete 48-case comparison: <repository>/benchmarks/cache_matrix/results/<UTC-timestamp>/report.md
```

Each new results directory contains:

| File | Content |
| --- | --- |
| `before.txt` | Four complete baseline samples, with round labels and machine information |
| `after.txt` | Four complete candidate samples, with round labels and machine information |
| `report.md` | Source identities, harness hash, environment, commands, medians, time ranges and per-case changes |
| `candidate.patch` | Binary-capable Git diff from the baseline commit to the candidate tree |

The command exits unsuccessfully for failed builds, failed benchmark assertions,
missing or unexpected cases, malformed measurements, or incorrect sample counts.
An interrupted or failed comparison must not be used as a completed performance
report. Errors caught by the runner leave an incomplete report and any available
samples; forced termination may leave only partial artifacts. Existing results
directories cannot be overwritten.

Append the experiment, outcome, all 48 numeric comparisons, and artifact links to
[HISTORY.md](../../HISTORY.md). Review regressions and allocation changes. Stage
and commit the results with the experiment, including discarded candidates. If
source code changes after measurement, rerun against the original baseline.

## Matrix and measurement contract

The authoritative workload implementation is
[cache_baseline_benchmark_test.go](../../cache_baseline_benchmark_test.go).

| Dimension | Values |
| --- | --- |
| Operation | Get, Set, Mixed |
| Workers | 1, 8, using RunParallel with default parallelism and `-cpu=1,8` |
| Policy | Default, MaxAge only (one hour), GCTime only (one hour), MaxEntries only (1,024) |
| Keys | One shared hot key; 1,024 naturally hashed keys split into disjoint worker stripes |

There are 48 cases per version. Each case has its own client, prepared string
keys and integer values 42 and 43. Population and warm-up occur outside timing.
Get measures hits; Set measures overwrites. Stored values are checked after timing.

Mixed alternates Set and Get on the same key in each worker, then advances to
the next key. One operation is one API call, not a Set/Get pair. It is approximately
50% reads and 50% writes: each worker can finish with one extra Set. Concurrent
writers on the hot key may interleave; a Get accepts either prepared value.

Expiration and eviction do not occur in the main matrix. Add targeted workloads
when changing expiration, idle collection, eviction, policy combinations, or
behavior outside the cache. These workloads supplement the full matrix.

## Reproduce and interpret results

The runner builds two separate test binaries without race or coverage
instrumentation. `GOFLAGS` is cleared, `GOWORK=off` and `GOTOOLCHAIN=local` are
set for Go commands. Both snapshots use the same installed Go toolchain.
Keep the machine idle and preserve the same runtime settings for both versions.

Four rounds run sequentially in before/after, after/before, before/after,
after/before order. Each binary executes:

```sh
<binary> -test.run='^$' -test.bench='^BenchmarkCacheBaseline$' \
  -test.cpu=1,8 -test.benchmem -test.benchtime=300ms -test.count=1
```

For each metric, the median is the average of the middle two sorted samples.
The report retains zeros for B/op and allocs/op and shows minimum–maximum time
ranges. Negative time change means faster execution. Parallel ns/op measures
aggregate throughput, not individual request latency. Every row is reported
separately; there is no combined performance score or automatic percentage gate.
Go truncates allocs/op to an integer; Mixed may show zero with nonzero B/op.
Four samples describe trends; small changes or noisy ranges require additional
independent runs and, when needed, more samples for statistical analysis.

Use a longer common duration or an explicit new destination when needed:

```sh
task bench-cache BASELINE=<commit> BENCHTIME=1s OUTPUT=benchmarks/cache_matrix/results/<experiment>
```

Without Task, run:

```sh
go run ./benchmarks/cache_matrix -baseline <commit> -benchtime 300ms
```

To reconstruct a recorded candidate, export the report's baseline commit, then
apply `candidate.patch` with `git apply --binary` in that export. The patch includes
new staged files; the candidate tree ID also identifies the exact source snapshot
in the original repository. Overlay the reconstructed candidate's harness onto a
separate baseline export before building the two benchmark binaries.
