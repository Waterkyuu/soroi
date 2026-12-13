# Performance optimization standard

These requirements apply to every performance optimization in soroi.

## Cache performance matrix

1. Record the pre-optimization Git commit before editing code and keep that
   baseline fixed throughout the experiment.
2. Stage the intended final candidate and run from the repository root:

   ```sh
   task bench-cache BASELINE=<pre-optimization-commit>
   ```

3. Review all 48 cases before committing. Rerun after code changes; selected
   cases, previous reports, estimates and correctness smoke runs cannot replace
   the complete comparison.
4. Add targeted benchmarks for other affected paths, including expiration,
   idle collection, eviction and policy combinations, when relevant.

Compare both versions with the same harness, toolchain, machine and runtime
settings. Collect four samples per case per version and use the mean of the
middle two sorted values as the median. The [runner guide](../benchmarks/cache_matrix/README.md)
defines the matrix, alternating run order, measurement units and reproduction.
Keep historical benchmark names and measurement semantics stable. Update the
harness, completeness checks, tests and guide together when matrix dimensions change.

## Experiment records

- Keep experiment records locally under `benchmarks/cache_matrix/results/`.
  Use a separate directory for each run, including discarded candidates.
- Identify baseline and candidate revisions, what changed, why, and the outcome.
  Record commands, Go version, OS/architecture, CPU, workload, worker counts,
  sample count and summary statistic in the report.
- Record all 48 cases with before/after ns/op, B/op and allocs/op, including
  zeros, and the time change. Define one operation for additional workloads and
  report them separately. Explain unavailable or inapplicable measurements.
- Retain the raw samples, report and candidate patch together locally. Summarize
  the baseline, change and measured outcome in the optimization commit.
- Include regressions and inconclusive results. Do not infer overall improvement
  from selected cases or a combined score. Small changes or noisy ranges require
  additional sampling before making statistical claims.
- Record failed runs, their errors and missing metrics. Incomplete runs do not
  satisfy validation; fix and rerun when possible.
