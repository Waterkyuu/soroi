# Benchmarks

This directory contains the routine soroi performance matrix, optional
cross-library comparisons, business workload simulations and recorded results.

## Directories

| Directory | Purpose |
| --- | --- |
| [console/](console/README.md) | Visual stress console displaying per-workload throughput, allocations, cache hits and actual loads. An independent Go 1.26 module runs against a local dataset. |
| [cache_matrix/](cache_matrix/README.md) | Routine before/after comparison of soroi revisions. Runs 48 Get, Set and mixed cases with four samples per version and reports medians. Uses the root Go module without third-party dependencies. |
| [cache_matrix/results/](cache_matrix/results/) | One directory per experiment, containing baseline and candidate samples, the comparison report and a source patch. |
| [cache_comparison/](cache_comparison/README.md) | Optional comparison with Otter: cached state reads, Fetch, writes, mixed traffic and cold bursts, including a Redis-backed source. An independent Go module isolates benchmark dependencies. |
| [cache_comparison/archive/](cache_comparison/archive/README.md) | Compressed historical raw samples, with original source revisions, checksums and extraction instructions. |
| [scenarios/](../docs/business-benchmarks.en-US.md) | Business workloads for hot-key expiration, Redis outages, downstream timeouts and batching. An independent Go module emits JSONL with latency, source-call counts, outcomes and resource usage. |

## Routine performance comparison

Record the baseline commit before optimizing, then stage the intended candidate
and run from the repository root:

```sh
task bench-cache BASELINE=<pre-optimization-commit>
```

The command prints the path to the completed report under `cache_matrix/results/`.
See the [runner guide](cache_matrix/README.md) for requirements and reproduction,
and the [performance standard](../references/performance-optimization.md) for
experiment records.

The comparison and scenario modules require Go 1.26 or later. Scenario runs also
require `redis-server`; the comparison module skips its Redis benchmark when the
server executable is unavailable. Their linked guides describe optional runs.

## Recorded results

The [performance history](../HISTORY.md) records experiments and their outcomes.
Top-level [English](benchmarks.en-US.md) and [Chinese](benchmarks.zh-CN.md) guides
describe earlier cache-benefit studies. `business-darwin-arm64.jsonl` contains
recorded business workload results.
