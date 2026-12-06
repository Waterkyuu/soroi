# Performance optimization standard

Read this standard before optimizing soroi. Run commands from the repository
root. The full cache matrix is required after every performance optimization,
including changes outside the cache; add benchmarks for other affected owners.

## Required workflow

1. Record the pre-optimization Git commit before editing code.
2. Implement the change and complete the formatting, lint, race-test and build
   checks required by the root [AGENTS.md](../AGENTS.md).
3. Stage only the intended changes, then run:

   ```sh
   task bench-cache BASELINE=<pre-optimization-commit>
   ```

4. Review all 48 cases and record the outcome and artifacts in HISTORY.md before
   committing. Rerun after changing code. AI agents must not replace the complete
   comparison with selected cases, prior reports, estimates or correctness smoke runs.

For runner requirements, commands, output files and reproduction, read the
[runner guide](../benchmarks/cache_matrix/README.md).

## Git records for performance experiments

- Before optimizing, record the pre-optimization Git commit and keep that baseline
  fixed for the experiment. Stage only the intended changes after the normal
  checks, then run `task bench-cache BASELINE=<commit>`. The runner freezes the
  index tree, rejects unstaged changes and new untracked Go sources, and applies
  the same candidate harness to both versions. Restage and rerun if code changes.
- Review all 48 rows, including regressions and allocation changes. Do not claim
  overall improvement from selected cases or a combined score. Four samples are
  descriptive; small changes or noisy ranges require additional independent runs
  and, when needed, more samples for statistical analysis.
- Preserve each run's `before.txt`, `after.txt`, `report.md` and `candidate.patch`
  under `benchmarks/cache_matrix/results/`. The patch is against the recorded
  baseline; the report identifies the frozen candidate tree and harness hash.
  Link these artifacts from HISTORY.md, record the disposition and commit them
  with the experiment. Never overwrite earlier runs. An incomplete run is a failed
  validation: record its error and missing metrics, then fix and rerun when possible.
- Maintain the root [HISTORY.md](../HISTORY.md) as the chronological record of
  performance experiments. Append an entry in the same change that records the
  experiment. Preserve earlier measurements when a method is superseded or
  reverted, and update its disposition. Include the baseline and candidate
  revisions, method, outcome, and links to the harness and raw samples.
- For cache read or write optimizations, record all 48 baseline
  cases defined below in HISTORY.md, with before/after ns/op, B/op, allocs/op
  and the time change. Record additional workloads such as alternating Set/Get
  separately and define what one operation measures. For historical backfills
  and diagnostic controls, identify unavailable or inapplicable measurements
  and the reason.
- Commit a record of every performance experiment, including diagnostic controls,
  rejected candidates, reverted changes and unmerged prototypes. If several
  methods are tried, identify each method and its results separately. A results-only
  commit on the experiment branch is sufficient for a discarded prototype.
- In the commit body, identify the baseline revision, describe what the candidate
  changed and why, and state the outcome. Record regressions and inconclusive
  results alongside improvements. If a run fails before producing measurements,
  record the failure and identify the missing metrics.
- Benchmark the baseline and candidate under the same conditions. Record the
  benchmark command, Go version, OS/architecture, CPU, workload, worker count,
  sample count and summary statistic. For cache experiments, specify the API,
  key distribution, read/write mix and enabled policies.
- Give numeric before-and-after results for each measured workload and worker
  count in the commit body. Include units and the absolute or percentage change.
  For Go operation benchmarks, use `-benchmem` and report ns/op, B/op and
  allocs/op, including zeros. Define one operation for batches and mixed workloads.
- Keep the benchmark harness and raw samples in Git, or reference their existing
  tracked paths and revisions. The commit body may point to a tracked report
  for reproduction details and full sample output.

One result bullet from the GCTime experiment illustrates the numeric format.

```text
- BenchmarkAtomicHotKey/Soroi/Get/GCTime (one key, 1 worker, median of 6 samples): 66.08 to 42.90 ns/op (-35.1%), 0 to 0 B/op, 0 to 0 allocs/op.
```

## Cache performance matrix

Measure warm reads with the public, untyped `client.Get(key)` and overwrites
with `soroi.Set(client, key, value)`. The executable matrix is defined in
[cache_baseline_benchmark_test.go](../cache_baseline_benchmark_test.go). Run Get,
Set and Mixed separately for every combination below: 16 cases per operation,
48 per revision. Keep the original 24 Get/Set names and measurement semantics
compatible with historical results.

| Key distribution | Default options | MaxAge only | GCTime only | MaxEntries only |
| --- | --- | --- | --- | --- |
| 1,024 distinct keys distributed by the client's default hash | 1 and 8 workers | 1 and 8 workers | 1 and 8 workers | 1 and 8 workers |
| One hot key shared by all workers | 1 and 8 workers | 1 and 8 workers | 1 and 8 workers | 1 and 8 workers |

- Use one client per case. The default policy uses `Options{}`. MaxAge only uses
  `Options{MaxAge: time.Hour}`. GCTime only uses `Options{GCTime: time.Hour}`.
  MaxEntries only uses `Options{MaxEntries: 1024}`; all prepared keys fit.
  Use the default clock and leave all other options at their defaults. This
  matrix measures enabled-policy overhead without expiration or eviction.
- Prepare string keys and integer values 42 and 43, populate the cache, and read every key once
  before timing. For 1,024 keys, assign each worker a disjoint stripe and cycle
  through it. For one hot key, all workers access the same key.
- In the Get loop, count one successful read per operation. In the Set loop,
  count one successful overwrite of an existing key per operation. Use two
  prepared values of the same type and check each Set error. Verify the stored
  values after stopping the timer so readback is excluded from Set time.
- In Mixed, each worker alternates Set and Get on the same key before moving to
  its next key. One operation is one Set or one Get, not a pair. The mix is
  approximately 50:50, with at most one extra Set per worker. Shared-key writers
  may interleave; reads must accept either prepared value and still require hits.
- Use `testing.B.RunParallel` with its default parallelism and `-cpu=1,8`.
  Record ns/op, B/op and allocs/op for all 48 cases, including zeros. Parallel
  ns/op is elapsed time divided by total completed operations across all workers.
- For a comparison, use the same harness, Go version, machine, run duration
  and sample count for both revisions. Run the binaries sequentially in
  alternating order: baseline/candidate, candidate/baseline, baseline/candidate,
  candidate/baseline. Collect four samples per case per version and use the mean
  of the middle two sorted values as the median. Keep raw samples and time ranges.
  Default sample duration is 300 ms; change it identically for both versions with
  `BENCHTIME`. Performance builds must not use race or coverage instrumentation.
- Add focused expiration, idle collection, capacity eviction or policy-combination
  benchmarks when changing those paths; they supplement the complete matrix.
  Read the [runner guide](../benchmarks/cache_matrix/README.md) for reproduction and
  result interpretation. Changing matrix dimensions also requires updating the
  runner's completeness validation, tests and this contract.
