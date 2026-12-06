# AGENTS.md

## Role and product

Act as a senior Go engineer working on soroi, a typed query client for Go 1.22
and later. Prefer simple, idiomatic solutions that are easy to test, avoid
over-engineering and excessive duplication, and fit the existing architecture.
Evaluate proposed approaches critically, explain meaningful tradeoffs, and
recommend a better approach when appropriate.

## Working principles

- Read the surrounding package, tests, and call sites before changing behavior.
- Keep changes focused on the requested outcome; do not refactor unrelated code.
- Preserve backward compatibility unless the task explicitly requires a breaking change.
- Prefer dependency injection and explicit ownership over package-level mutable state.
- Add or update tests when business behavior changes. Keep verification proportional
  to the change; do not add test infrastructure for simple configuration or documentation edits.
- Do not add dependencies unless the standard library or an existing dependency is insufficient.
- Do not add emojis to source code, comments, logs, or user-facing strings.
- Keep the library compatible with the Go version declared in `go.mod`.

## Code review

- Before inspecting code for defects, read this entire `AGENTS.md`, any applicable
  nested instructions, and [REVIEW.md](REVIEW.md), in that order.
- Follow the review standard's contract, reproduction, and responsibility checks
  before reporting a finding or assigning severity.
- Do not attribute caller-owned business logic errors or unsupported guarantees
  to implementation, API design, or architecture defects in soroi.
- Keep optional capability suggestions separate from verified defects; a feature
  proposal is not an existing API contract.

## Commands

Run commands from the repository root.

| Command | Purpose |
| --- | --- |
| `task` or `task help` | Show command usage. |
| `task fmt` | Format Go source files. |
| `task lint` | Run the configured linters without modifying files. |
| `task test` | Run the complete Go test suite with race detection. |
| `task test-cover` | Run tests with coverage and race detection. |
| `task build` | Compile the library. |
| `task bench-cache BASELINE=<commit>` | Compare the complete 48-case cache matrix against a pre-optimization commit. |
| `task hooks` | Configure the repository's Git hooks after installing Lefthook. |

Use `go test -race ./... -run TestName` for focused tests while iterating. Do not
reference Task targets that are absent from `Taskfile.yml`.

## Required workflow

1. Inspect the relevant implementation, tests, and call sites.
2. Implement the smallest coherent change.
3. Format changed Go files with `task fmt` and review resulting changes.
4. Run focused tests while iterating when behavior changes.
5. Before committing, run these checks in order:
   1. `task lint`
   2. `task test`
   3. `task build`
6. For every performance optimization, run the complete cache matrix after the
   final code change and before committing. This is mandatory for AI agents;
   do not substitute selected benchmarks, prior reports, or estimated results.
   Follow the performance workflow below and add relevant owner-specific
   benchmarks when the optimization also affects behavior outside the cache.
7. If a local check or CI workflow fails because of the current change, fix it and
   rerun the check. If the failure is demonstrably unrelated to the current commit,
   leave unrelated code untouched and report the failure clearly.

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
- Maintain the root [HISTORY.md](HISTORY.md) as the chronological record of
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
[cache_baseline_benchmark_test.go](cache_baseline_benchmark_test.go). Run Get,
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
  Read the [runner guide](benchmarks/cache_matrix/README.md) for reproduction and
  result interpretation. Changing matrix dimensions also requires updating the
  runner's completeness validation, tests and this contract.

## Code organization

- Place code in the package that owns the behavior. Do not use an unrelated file
  or a generic utility package merely for convenience.
- Co-locate `*_test.go` files with the package that owns the behavior.
- Use file names that explain responsibility, such as `client.go` and `options.go`.
- Add directories only when they represent an actual owner or responsibility.
- Do not recreate a second implementation of a moved feature or introduce
  forwarding wrappers merely to preserve an obsolete internal layout.

## Go conventions

- Follow the Uber Go Style Guide and established patterns in the target package.
- Use `any` instead of `interface{}`.
- Use idiomatic snake_case file names, such as `query_options.go`.
- Keep functions focused and control flow easy to follow. Prefer early returns
  when they reduce nesting.
- Do not repeat identical conditions in adjacent `if` blocks when their bodies can
  share one guard without changing evaluation order or behavior. Combine such blocks
  into a single conditional.
- Wrap errors with useful context while preserving the original error for
  `errors.Is` and `errors.As`.
- Accept interfaces at the consumer when substitution is needed; otherwise
  prefer concrete types.
- Use struct embedding only for genuine composition, not to hide unrelated
  dependencies or fields.
- Define enums as typed constants with `iota` when sequential values are appropriate.
- Keep related constants together in a single `const` block.
- Avoid speculative abstractions and design patterns that add indirection
  without a current use case.

## Mandatory declaration comments

Write comments in English. Comments must explain a declaration's responsibility,
meaning, contract, or reason for existing instead of translating its syntax.

- Every named function and method, including unexported ones, must have a comment
  immediately above its declaration.
- Every named `struct` type, including unexported ones, and every field, including
  unexported and embedded fields, must have its own comment immediately above the
  declaration. Explain what the type represents or owns and each field's role,
  ownership, or invariant.
- Every constant, including unexported constants and each item inside a grouped
  `const` block, must have a comment explaining what the value represents or controls.
- Exported declaration comments must begin with the declaration name so that
  they satisfy Go documentation conventions.
- Add a nearby explanatory comment for an anonymous function only when its
  purpose, lifecycle, or side effects are not obvious from context.
- Do not add filler comments such as `// foo does foo`. Describe the behavior,
  invariant, unit, scope, or design reason that a reader needs to know.
- For code review fixes, add inline comments explaining the triggering case and
  why the fix works.
- Avoid over-engineering and unnecessary abstractions.

## Testing

- For every new feature, write unit tests and end-to-end tests before implementing.
- Test observable behavior rather than implementation details.
- Use table-driven tests when several cases share the same setup and assertion shape.
- Cover success, failure, cancellation, and boundary cases when relevant.
- Keep tests deterministic; do not depend on real network services, wall-clock
  timing, or global mutable state.
- Inject external dependencies so they can be replaced with small test doubles.


## Document

- Before creating or reorganizing developer guides, read and follow
  [the developer documentation template](reference/developer-documentation-template.md).
  Keep setup, runnable usage, and expected results ahead of implementation details.
- New features require matching `docs/xxxx.en-US.md` and `docs/xxxx.zh-CN.md` guides;
  fixes update existing guides when needed.
- Use formal technical documentation: purpose, runnable examples, API contracts,
  and limitations. Avoid conversational wording.
- Keep both languages aligned and verify example output.
- Use `docs` as the website source. Register new guides in generation, navigation,
  homepage, and README links. Build the website and verify both locales, links,
  and search coverage.
